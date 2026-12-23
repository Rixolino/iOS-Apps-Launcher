// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.util.zip.Deflater;

public final class CgbiPngTest {
    public static void main(String[] args) throws IOException {
        // Two BGRA pixels: opaque red, then half-transparent premultiplied blue (Sub filter).
        byte[] raw = {1, 0, 0, (byte) 255, (byte) 255, (byte) 128, 0, 1, (byte) 129};
        Deflater d = new Deflater(9, true);
        d.setInput(raw);
        d.finish();
        byte[] packed = new byte[64];
        int n = d.deflate(packed);
        d.end();
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        DataOutputStream out = new DataOutputStream(bytes);
        out.write(new byte[]{(byte) 137, 'P', 'N', 'G', 13, 10, 26, 10});
        chunk(out, "CgBI", new byte[4]);
        chunk(out, "IHDR", new byte[]{0, 0, 0, 2, 0, 0, 0, 1, 8, 6, 0, 0, 0});
        chunk(out, "IDAT", java.util.Arrays.copyOf(packed, n));
        chunk(out, "IEND", new byte[0]);
        CgbiPng.Image image = CgbiPng.decode(bytes.toByteArray());
        check(image != null && image.width == 2 && image.height == 1);
        check(image.argb[0] == 0xffff0000);
        check(image.argb[1] == 0x800000ff);
        check(CgbiPng.decode(new byte[]{1, 2, 3}) == null);
        check(CgbiPng.decode(java.util.Arrays.copyOf(bytes.toByteArray(), 50)) == null);
        System.out.println("CgbiPngTest OK");
    }

    private static void chunk(DataOutputStream out, String type, byte[] data) throws IOException {
        out.writeInt(data.length);
        out.writeBytes(type);
        out.write(data);
        out.writeInt(0);  // the decoder does not check CRCs
    }

    private static void check(boolean ok) {
        if (!ok) throw new AssertionError();
    }
}
