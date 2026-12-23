// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import android.graphics.Bitmap;
import android.graphics.BitmapFactory;

import java.io.File;
import java.io.IOException;
import java.nio.file.Files;

/** Loads an app bundle's PNG icon, ordinary or Apple's CgBI. Null when neither decodes. */
final class AppIcons {
    private AppIcons() { }

    static Bitmap load(File file) {
        if (file == null || !file.isFile() || file.length() > 4L << 20) return null;
        try {
            byte[] data = Files.readAllBytes(file.toPath());
            CgbiPng.Image image = CgbiPng.decode(data);
            if (image != null)
                return Bitmap.createBitmap(image.argb, image.width, image.height, Bitmap.Config.ARGB_8888);
            return BitmapFactory.decodeByteArray(data, 0, data.length);
        } catch (IOException | RuntimeException unreadable) {
            return null;
        }
    }
}
