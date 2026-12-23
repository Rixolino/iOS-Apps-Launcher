// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import java.io.ByteArrayOutputStream;
import java.nio.ByteBuffer;
import java.util.zip.DataFormatException;
import java.util.zip.Inflater;

/**
 * The PNG variant Xcode writes into app bundles: a CgBI chunk, image data deflated
 * without the zlib header, and pixels as premultiplied BGRA. Android cannot decode it.
 * Only 8-bit RGBA without interlace, which icons are; null for anything else.
 * Pure Java, so tests/android/CgbiPngTest.java runs it on a JVM.
 */
final class CgbiPng {
    private static final int MAX_SIDE = 1024;

    static final class Image {
        final int width, height;
        final int[] argb;  // not premultiplied, as Bitmap.createBitmap takes it

        private Image(int width, int height, int[] argb) {
            this.width = width;
            this.height = height;
            this.argb = argb;
        }
    }

    private CgbiPng() { }

    static Image decode(byte[] png) {
        if (png == null || png.length < 8 || png[1] != 'P' || png[2] != 'N' || png[3] != 'G') return null;
        ByteBuffer in = ByteBuffer.wrap(png, 8, png.length - 8);
        ByteArrayOutputStream idat = new ByteArrayOutputStream();
        boolean apple = false;
        int width = 0, height = 0;
        while (in.remaining() >= 12) {
            int length = in.getInt(), type = in.getInt();
            if (length < 0 || length > in.remaining() - 4) return null;
            int start = in.position();
            if (type == 0x43674249) {  // CgBI
                apple = true;
            } else if (type == 0x49484452) {  // IHDR
                if (length != 13) return null;
                width = in.getInt();
                height = in.getInt();
                if (in.get() != 8 || in.get() != 6 || in.get() != 0 || in.get() != 0 || in.get() != 0) return null;
            } else if (type == 0x49444154) {  // IDAT
                idat.write(png, start, length);
            } else if (type == 0x49454e44) {  // IEND
                break;
            }
            in.position(start + length + 4);  // past the CRC
        }
        if (!apple || width <= 0 || height <= 0 || width > MAX_SIDE || height > MAX_SIDE) return null;
        int stride = width * 4;
        byte[] raw = new byte[(stride + 1) * height];
        Inflater inflater = new Inflater(true);
        try {
            inflater.setInput(idat.toByteArray());
            for (int done = 0; done < raw.length; ) {
                int n = inflater.inflate(raw, done, raw.length - done);
                if (n == 0) return null;
                done += n;
            }
        } catch (DataFormatException bad) {
            return null;
        } finally {
            inflater.end();
        }
        byte[] line = new byte[stride], above = new byte[stride];
        int[] argb = new int[width * height];
        for (int y = 0; y < height; y++) {
            int at = y * (stride + 1), filter = raw[at];
            if (filter < 0 || filter > 4) return null;
            for (int i = 0; i < stride; i++) {
                int a = i < 4 ? 0 : line[i - 4] & 255, b = above[i] & 255, c = i < 4 ? 0 : above[i - 4] & 255;
                int add = filter == 1 ? a : filter == 2 ? b : filter == 3 ? (a + b) / 2
                        : filter == 4 ? paeth(a, b, c) : 0;
                line[i] = (byte) (raw[at + 1 + i] + add);
            }
            for (int x = 0; x < width; x++) {
                int alpha = line[x * 4 + 3] & 255;
                argb[y * width + x] = alpha << 24 | straight(line[x * 4 + 2], alpha) << 16
                        | straight(line[x * 4 + 1], alpha) << 8 | straight(line[x * 4], alpha);
            }
            byte[] swap = above;
            above = line;
            line = swap;
        }
        return new Image(width, height, argb);
    }

    private static int straight(byte value, int alpha) {
        return alpha == 0 ? 0 : Math.min(255, ((value & 255) * 255 + alpha / 2) / alpha);
    }

    private static int paeth(int a, int b, int c) {
        int p = a + b - c, pa = Math.abs(p - a), pb = Math.abs(p - b), pc = Math.abs(p - c);
        return pa <= pb && pa <= pc ? a : pb <= pc ? b : c;
    }
}
