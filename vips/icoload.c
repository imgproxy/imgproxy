// ICO loader
//
// See: https://en.wikipedia.org/wiki/ICO_(file_format)

#include "vips.h"

#include <stdlib.h>
#include <stdint.h>
#include <stdbool.h>
#include <string.h>

// Maximum size of an ICO entry data block.
// Maximum image size in ICO is 256x256 pixels,
// which gives a maximum of 256 * 256 * 4 bytes for raw RGBA data.
// 10 MB should be enough for any ICO entry data block,
// even if an embedded PNG contains metadata.
// Data blocks larger than this should be considered malicious.
#define MAX_ICO_ENTRY_DATA_SIZE (10 * 1024 * 1024)

/**
 * ICO ForeignLoad VIPS class implementation (generic)
 */
typedef struct _VipsForeignLoadIco {
  VipsForeignLoad parent_object;
  VipsSource *source;

  VipsImage **internal; // internal image
} VipsForeignLoadIco;

typedef VipsForeignLoadClass VipsForeignLoadIcoClass;

G_DEFINE_ABSTRACT_TYPE(VipsForeignLoadIco, vips_foreign_load_ico,
    VIPS_TYPE_FOREIGN_LOAD);

static void
vips_foreign_load_ico_dispose(GObject *gobject)
{
  VipsForeignLoadIco *ico = (VipsForeignLoadIco *) gobject;

  VIPS_UNREF(ico->source);

  G_OBJECT_CLASS(vips_foreign_load_ico_parent_class)->dispose(gobject);
}

static int
vips_foreign_load_ico_build(VipsObject *object)
{
  VipsForeignLoadIco *ico = (VipsForeignLoadIco *) object;

  return VIPS_OBJECT_CLASS(vips_foreign_load_ico_parent_class)
      ->build(object);
}

static VipsForeignFlags
vips_foreign_load_ico_get_flags(VipsForeignLoad *load)
{
  return VIPS_FOREIGN_SEQUENTIAL;
}

/**
 * Checks if the source is a ICO image
 */
static gboolean
vips_foreign_load_ico_source_is_a_source(VipsSource *source)
{
  // There is no way of detecting ICO files (it has no signature).
  // However, vips requires this method to be present.
  unsigned char *buf = vips_source_sniff(source, 4);
  if (!buf) {
    vips_error("vips_foreign_load_ico_source_is_a_source", "unable to sniff source");
    return 0;
  }

  return buf[0] == 0 && buf[1] == 0 && buf[2] == 1 && buf[3] == 0;
}

/**
 * Checks if the ICO image is a PNG image.
 */
static bool
vips_foreign_load_ico_is_png(VipsForeignLoadIco *ico, VipsPel *data, uint32_t data_size)
{
  // Check if the ICO data is PNG
  // ICO files can contain PNG images, so we need to check the magic bytes
  if (data_size < 8) {
    return false; // Not enough data to be a PNG
  }

  // Check the PNG signature
  return (data[0] == 137 && data[1] == 'P' && data[2] == 'N' &&
      data[3] == 'G' && data[4] == '\r' && data[5] == '\n' &&
      data[6] == 26 && data[7] == '\n');
}

void
vips_foreign_load_ico_free_buffer(
    VipsObject *self,
    gpointer user_data)
{
  VIPS_FREE(user_data);
}

/**
 * Returns the image dimension stored in an ICO directory entry.
 * It takes a single byte, so 256 is stored as 0.
 */
static int
vips_foreign_load_ico_dimension(uint8_t value)
{
  return value == 0 ? 256 : value;
}

/**
 * Loads the header of the ICO image from the source.
 */
static int
vips_foreign_load_ico_header(VipsForeignLoad *load)
{
  VipsForeignLoadIco *ico = (VipsForeignLoadIco *) load;

  // Rewind the source to the beginning
  if (vips_source_rewind(ico->source))
    return -1;

  ICONDIR_IcoHeader file_header;

  // Read the header
  if (vips_foreign_load_read_full(ico->source, &file_header, sizeof(file_header)) <= 0) {
    vips_error("vips_foreign_load_ico_header", "unable to read file header from the source");
    return -1;
  }

  // Get the image count from the file header
  uint16_t count = GUINT16_FROM_LE(file_header.image_count);

  // Now, let's find the largest image in the set. The same size is often stored
  // in several color depths, so we take the deepest one of them.
  ICONDIRENTRY_IcoHeader largest_image_header;
  memset(&largest_image_header, 0, sizeof(largest_image_header));

  int largest_area = 0;
  uint16_t largest_bpp = 0;

  for (int i = 0; i < count; i++) {
    ICONDIRENTRY_IcoHeader image_header;

    // Read the next header
    if (vips_foreign_load_read_full(ico->source, &image_header, sizeof(image_header)) <= 0) {
      vips_error("vips_foreign_load_ico_header", "unable to read file header from the source");
      return -1;
    }

    int area = vips_foreign_load_ico_dimension(image_header.width) *
        vips_foreign_load_ico_dimension(image_header.height);
    uint16_t bpp = GUINT16_FROM_LE(image_header.bpp);

    // Update the largest image header
    if (area > largest_area || (area == largest_area && bpp > largest_bpp)) {
      memcpy(&largest_image_header, &image_header, sizeof(largest_image_header));
      largest_area = area;
      largest_bpp = bpp;
    }
  }

  // We failed to find any image which fits
  if (largest_image_header.data_offset == 0) {
    vips_error("vips_foreign_load_ico_header", "ICO file has no image which fits");
    return -1;
  }

  // Let's move to the ico image data offset.
  if (vips_source_seek(ico->source, GUINT32_FROM_LE(largest_image_header.data_offset), SEEK_SET) < 1) {
    vips_error("vips_foreign_load_ico_header", "unable to seek to ICO image data");
    return -1;
  }

  // Read the image into memory (otherwise, it would be too complex to handle). It's fine for ICO:
  // ICO files are usually small, and we can read them into memory without any issues.
  uint32_t data_size = GUINT32_FROM_LE(largest_image_header.data_size);

  // Check if the data size exceeds the maximum allowed ICO entry data size.
  if (data_size > MAX_ICO_ENTRY_DATA_SIZE) {
    vips_error("vips_foreign_load_ico_header", "ICO image data is too large");
    return -1;
  }

  // BMP file explicitly excludes BITMAPFILEHEADER, so we need to add it manually. We reserve
  // space for it at the beginning of the data buffer.
  uint32_t full_data_size = data_size + BMP_FILE_HEADER_LEN;
  VipsPel *data = (VipsPel *) VIPS_MALLOC(NULL, full_data_size);
  if (!data) {
    vips_error("vips_foreign_load_ico_header", "unable to allocate memory for ICO image data");
    return -1;
  }

  void *actual_data = data + BMP_FILE_HEADER_LEN;

  if (vips_foreign_load_read_full(ico->source, actual_data, data_size) <= 0) {
    vips_error("vips_foreign_load_ico_header", "unable to read ICO image data from the source");
    VIPS_FREE(data);
    return -1;
  }

  // Now, let's load the internal image
  ico->internal = (VipsImage **) vips_object_local_array(VIPS_OBJECT(load), 1);

  if (vips_foreign_load_ico_is_png(ico, actual_data, data_size)) {
    if (
        vips_pngload_buffer(
            actual_data, data_size,
            &ico->internal[0],
            "access", VIPS_ACCESS_SEQUENTIAL,
            NULL) < 0) {
      VIPS_FREE(data);
      vips_error("vips_foreign_load_ico_header", "unable to load ICO image as PNG");
      return -1;
    }
  }
  else {
    // Otherwise, we assume it's a BMP image.
    // According to ICO file format, it explicitly excludes BITMAPFILEHEADER (why???),
    // hence, we need to restore it to make bmp loader work.

    // Ensure the data buffer is large enough to contain the BMP header.
    if (data_size < BMP_BITMAP_INFO_HEADER_LEN) {
      vips_error("vips_foreign_load_ico_header", "ICO image data is too small to contain a valid BMP header");
      VIPS_FREE(data);
      return -1;
    }

    // The BMP header reconstruction below assumes a plain BITMAPINFOHEADER
    uint32_t info_header_len;
    memcpy(&info_header_len, (uint8_t *) actual_data, sizeof(info_header_len));

    if (GUINT32_FROM_LE(info_header_len) != BMP_BITMAP_INFO_HEADER_LEN) {
      vips_error("vips_foreign_load_ico_header", "unexpected BMP header length");
      VIPS_FREE(data);
      return -1;
    }

    // Read height, bpp and num_colors from the BITMAPINFOHEADER.
    // Use memcpy since the data is not guaranteed to be aligned.
    int32_t height;
    uint16_t bpp;
    uint32_t num_colors;
    memcpy(&height, (uint8_t *) actual_data + 8, sizeof(height));
    memcpy(&bpp, (uint8_t *) actual_data + 14, sizeof(bpp));
    memcpy(&num_colors, (uint8_t *) actual_data + 32, sizeof(num_colors));

    height = GINT32_FROM_LE(height);
    bpp = GUINT16_FROM_LE(bpp);
    num_colors = GUINT32_FROM_LE(num_colors);

    uint64_t palette_colors;

    if ((num_colors == 0) && (bpp <= 8)) {
      // If there are no colors and bpp is <= 8, we assume it's a palette image
      palette_colors = (uint64_t) 1 << bpp;
    }
    else {
      // Otherwise, we use the number of colors
      palette_colors = num_colors;
    }

    // The palette must fit into the data we have
    if (palette_colors > 256 && bpp <= 8) {
      vips_error("vips_foreign_load_ico_header", "invalid BMP palette size");
      VIPS_FREE(data);
      return -1;
    }

    uint64_t pix_offset = BMP_FILE_HEADER_LEN + BMP_BITMAP_INFO_HEADER_LEN + 4 * palette_colors;

    if (pix_offset > full_data_size) {
      vips_error("vips_foreign_load_ico_header", "invalid BMP palette size");
      VIPS_FREE(data);
      return -1;
    }

    // ICO file used to store alpha mask. By historical reasons, height of the ICO bmp
    // is still stored doubled to cover the alpha mask data even if they're zero
    // or not present.
    height = height / 2;

    uint32_t file_size_le = GUINT32_TO_LE(full_data_size);
    uint32_t reserved = 0;
    uint32_t pix_offset_le = GUINT32_TO_LE((uint32_t) pix_offset);
    int32_t height_le = GINT32_TO_LE(height);

    // Magic bytes
    data[0] = 'B';
    data[1] = 'M';

    // Size of the BMP file (data size + BMP file header length)
    memcpy(data + 2, &file_size_le, sizeof(file_size_le));
    memcpy(data + 6, &reserved, sizeof(reserved));                      // reserved
    memcpy(data + 10, &pix_offset_le, sizeof(pix_offset_le));           // offset to the pixel data
    memcpy((uint8_t *) actual_data + 8, &height_le, sizeof(height_le)); // height

    if (
        vips_bmpload_buffer(
            data, full_data_size,
            &ico->internal[0],
            "access", VIPS_ACCESS_SEQUENTIAL,
            NULL) < 0) {
      VIPS_FREE(data);
      vips_error("vips_foreign_load_ico_header", "unable to load ICO image as BMP");
      return -1;
    }
  }

  // It is recommended that we free the buffer in postclose callback
  g_signal_connect(
      ico->internal[0], "postclose",
      G_CALLBACK(vips_foreign_load_ico_free_buffer), data);

  // Check that target dimensions match the source dimensions.
  int lhw = vips_foreign_load_ico_dimension(largest_image_header.width);
  int lhh = vips_foreign_load_ico_dimension(largest_image_header.height);

  if (vips_image_get_width(ico->internal[0]) != lhw ||
      vips_image_get_height(ico->internal[0]) != lhh) {
    vips_error("vips_foreign_load_ico_header", "ICO image has unexpected dimensions");
    return -1;
  }

  // Copy the image metadata parameters to the load->out image.
  // This should be sufficient, as we do not care much about the rest of the
  // metadata inside .ICO files. At least, at this stage.
  vips_image_init_fields(
      load->out,
      vips_image_get_width(ico->internal[0]),
      vips_image_get_height(ico->internal[0]),
      vips_image_get_bands(ico->internal[0]),
      vips_image_get_format(ico->internal[0]),
      vips_image_get_coding(ico->internal[0]),
      vips_image_get_interpretation(ico->internal[0]),
      vips_image_get_xres(ico->internal[0]),
      vips_image_get_yres(ico->internal[0]));

  vips_source_minimise(ico->source);

  return 0;
}

/**
 * Loads a ICO image from the source.
 */
static int
vips_foreign_load_ico_load(VipsForeignLoad *load)
{
  VipsForeignLoadIco *ico = (VipsForeignLoadIco *) load;
  VipsImage *image = ico->internal[0];

  // Just copy the internal image to the output image
  if (vips_image_write(image, load->real)) {
    vips_error("vips_foreign_load_ico_load", "unable to copy ICO image to output");
    return -1;
  }

  return 0;
}

static void
vips_foreign_load_ico_class_init(VipsForeignLoadIcoClass *class)
{
  GObjectClass *gobject_class = G_OBJECT_CLASS(class);
  VipsObjectClass *object_class = (VipsObjectClass *) class;
  VipsForeignClass *foreign_class = (VipsForeignClass *) class;
  VipsForeignLoadClass *load_class = (VipsForeignLoadClass *) class;

  gobject_class->dispose = vips_foreign_load_ico_dispose;
  gobject_class->set_property = vips_object_set_property;
  gobject_class->get_property = vips_object_get_property;

  object_class->nickname = "icoload_base";
  object_class->description = "load ico image (internal format for video thumbs)";
  object_class->build = vips_foreign_load_ico_build;

  load_class->get_flags = vips_foreign_load_ico_get_flags;
  load_class->header = vips_foreign_load_ico_header;
  load_class->load = vips_foreign_load_ico_load;
}

static void
vips_foreign_load_ico_init(VipsForeignLoadIco *load)
{
}

typedef struct _VipsForeignLoadIcoSource {
  VipsForeignLoadIco parent_object;

  VipsSource *source;
} VipsForeignLoadIcoSource;

typedef VipsForeignLoadIcoClass VipsForeignLoadIcoSourceClass;

G_DEFINE_TYPE(VipsForeignLoadIcoSource, vips_foreign_load_ico_source,
    vips_foreign_load_ico_get_type());

static int
vips_foreign_load_ico_source_build(VipsObject *object)
{
  VipsForeignLoadIco *ico = (VipsForeignLoadIco *) object;
  VipsForeignLoadIcoSource *source =
      (VipsForeignLoadIcoSource *) object;

  if (source->source) {
    ico->source = source->source;
    g_object_ref(ico->source);
  }

  return VIPS_OBJECT_CLASS(vips_foreign_load_ico_source_parent_class)
      ->build(object);
}

static void
vips_foreign_load_ico_source_class_init(
    VipsForeignLoadIcoSourceClass *class)
{
  GObjectClass *gobject_class = G_OBJECT_CLASS(class);
  VipsObjectClass *object_class = (VipsObjectClass *) class;
  VipsOperationClass *operation_class = VIPS_OPERATION_CLASS(class);
  VipsForeignLoadClass *load_class = (VipsForeignLoadClass *) class;

  gobject_class->set_property = vips_object_set_property;
  gobject_class->get_property = vips_object_get_property;

  object_class->nickname = "icoload_source";
  object_class->description = "load image from ico source";
  object_class->build = vips_foreign_load_ico_source_build;

  load_class->is_a_source = vips_foreign_load_ico_source_is_a_source;

  VIPS_ARG_OBJECT(class, "source", 1,
      "Source",
      "Source to load from",
      VIPS_ARGUMENT_REQUIRED_INPUT,
      G_STRUCT_OFFSET(VipsForeignLoadIcoSource, source),
      VIPS_TYPE_SOURCE);
}

static void
vips_foreign_load_ico_source_init(VipsForeignLoadIcoSource *source)
{
}

typedef struct _VipsForeignLoadIcoBuffer {
  VipsForeignLoadIco parent_object;

  /* Load from a buffer.
   */
  VipsBlob *blob;

} VipsForeignLoadIcoBuffer;

typedef VipsForeignLoadIcoClass VipsForeignLoadIcoBufferClass;

G_DEFINE_TYPE(VipsForeignLoadIcoBuffer, vips_foreign_load_ico_buffer,
    vips_foreign_load_ico_get_type());

static int
vips_foreign_load_ico_buffer_build(VipsObject *object)
{
  VipsForeignLoadIco *ico = (VipsForeignLoadIco *) object;
  VipsForeignLoadIcoBuffer *buffer = (VipsForeignLoadIcoBuffer *) object;

  if (buffer->blob &&
      !(ico->source = vips_source_new_from_memory(
            VIPS_AREA(buffer->blob)->data,
            VIPS_AREA(buffer->blob)->length)))
    return -1;

  return VIPS_OBJECT_CLASS(vips_foreign_load_ico_buffer_parent_class)
      ->build(object);
}

/**
 * Checks if the source is a ICO image
 */
static gboolean
vips_foreign_load_ico_buffer_is_a_buffer(const void *buf, size_t len)
{
  if (len < 4) {
    vips_error("vips_foreign_load_ico_buffer_is_a_buffer", "buffer too short");
    return 0;
  }

  return ((VipsPel *) buf)[0] == 0 && ((VipsPel *) buf)[1] == 0 && ((VipsPel *) buf)[2] == 1 && ((VipsPel *) buf)[3] == 0;
}

static void
vips_foreign_load_ico_buffer_class_init(VipsForeignLoadIcoBufferClass *class)
{
  GObjectClass *gobject_class = G_OBJECT_CLASS(class);
  VipsObjectClass *object_class = (VipsObjectClass *) class;
  VipsForeignLoadClass *load_class = (VipsForeignLoadClass *) class;

  gobject_class->set_property = vips_object_set_property;
  gobject_class->get_property = vips_object_get_property;

  object_class->nickname = "icoload_buffer";
  object_class->description = "load ico from buffer";
  object_class->build = vips_foreign_load_ico_buffer_build;

  load_class->is_a_buffer = vips_foreign_load_ico_buffer_is_a_buffer;

  VIPS_ARG_BOXED(class, "buffer", 1,
      "Buffer",
      "Buffer to load from",
      VIPS_ARGUMENT_REQUIRED_INPUT,
      G_STRUCT_OFFSET(VipsForeignLoadIcoBuffer, blob),
      VIPS_TYPE_BLOB);
}

static void
vips_foreign_load_ico_buffer_init(VipsForeignLoadIcoBuffer *buffer)
{
}

/**
 * vips_icoload_buffer:
 * @buf: (array length=len) (element-type guint8): memory area to load
 * @len: (type gsize): size of memory area
 * @out: (out): image to write
 * @...: `NULL`-terminated list of optional named arguments
 *
 * Exactly as [ctor@Image.pngload], but read from a PNG-formatted memory block.
 *
 * You must not free the buffer while @out is active. The
 * [signal@Object::postclose] signal on @out is a good place to free.
 *
 * ::: seealso
 *     [ctor@Image.pngload].
 *
 * Returns: 0 on success, -1 on error.
 */
int
vips_icoload_buffer(void *buf, size_t len, VipsImage **out, ...)
{
  va_list ap;
  VipsBlob *blob;
  int result;

  /* We don't take a copy of the data or free it.
   */
  blob = vips_blob_new(NULL, buf, len);

  va_start(ap, out);
  result = vips_call_split("icoload_buffer", ap, blob, out);
  va_end(ap);

  vips_area_unref(VIPS_AREA(blob));

  return result;
}

/**
 * vips_icoload_source:
 * @source: source to load
 * @out: (out): image to write
 * @...: `NULL`-terminated list of optional named arguments
 *
 * Read a RAWRGB-formatted memory block into a VIPS image.
 *
 * Returns: 0 on success, -1 on error.
 */
int
vips_icoload_source(VipsSource *source, VipsImage **out, ...)
{
  va_list ap;
  int result;

  va_start(ap, out);
  result = vips_call_split("icoload_source", ap, source, out);
  va_end(ap);

  return result;
}

// wrapper function which hiders varargs (...) from CGo
int
vips_icoload_source_go(VipsImgproxySource *source, VipsImage **out, ImgproxyLoadOptions lo)
{
  return vips_icoload_source(VIPS_SOURCE(source), out, "access", VIPS_ACCESS_SEQUENTIAL, NULL);
}
