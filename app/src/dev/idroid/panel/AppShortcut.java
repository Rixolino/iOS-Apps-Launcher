// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import android.content.Context;
import android.content.Intent;
import android.content.pm.ShortcutInfo;
import android.content.pm.ShortcutManager;
import android.graphics.Bitmap;
import android.graphics.drawable.Icon;
import android.os.Build;

/**
 * The Android-home-screen side of a container instance (IosApps): a pinned shortcut whose
 * tap is indistinguishable from opening a separate Android app per iOS app. It carries no
 * app data of its own: MainActivity boots iOS if needed and opens the bundle (OPEN_APP),
 * so the shortcut, the Settings row and an {@code idroid://app/<bundleId>} link all land
 * in the same place. iOS itself cannot be split per app (see IosApps), so the instances
 * share the one guest system and its per-app iOS containers, exactly as on an iPhone.
 */
final class AppShortcut {
    static final String ACTION = "dev.idroid.panel.OPEN_APP";
    static final String EXTRA_BUNDLE = "bundle";
    /** Slim mode: boot launchd with only the essential and Android-backed daemons, then open the app. */
    static final String EXTRA_SLIM = "slim";
    /** Frameworks-only mode: the guest path of the one executable to boot (no launchd at all). */
    static final String EXTRA_GUEST_EXE = "guest_exe";
    /** Display-only mode: launchd with backboardd and essentials only, then open the app. */
    static final String EXTRA_DISPLAY = "display";
    /** The instance's display name and icon file, for its Android task description. */
    static final String EXTRA_LABEL = "label";
    static final String EXTRA_ICON = "icon";

    private AppShortcut() { }

    /** The intent that opens `bundleId` in iOS, as a pinned shortcut or a deep link sends it. */
    static Intent launchIntent(Context c, String bundleId) {
        return new Intent(c, MainActivity.class)
                .setAction(ACTION)
                .putExtra(EXTRA_BUNDLE, bundleId)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_REORDER_TO_FRONT);
    }

    /**
     * One app as a separate Android instance: its own task (NEW_DOCUMENT on its
     * idroid://app/<bundleId> URI, so recents shows one entry per app instance), with
     * its name and icon carried for the task description MainActivity sets.
     */
    static Intent instanceIntent(Context c, IosApps.Entry e) {
        Intent intent = launchIntent(c, e.bundleId);
        intent.setData(android.net.Uri.parse("idroid://app/" + e.bundleId));
        intent.addFlags(Intent.FLAG_ACTIVITY_NEW_DOCUMENT);
        intent.putExtra(EXTRA_LABEL, e.label);
        if (e.icon != null) intent.putExtra(EXTRA_ICON, e.icon.getPath());
        return intent;
    }

    /** The slim mode intent: minimal daemon set, then this bundle opened directly. */
    static Intent launchSlimIntent(Context c, String bundleId) {
        return launchIntent(c, bundleId).putExtra(EXTRA_SLIM, "true");
    }

    /** The slim mode instance intent. */
    static Intent launchSlimIntent(Context c, IosApps.Entry e) {
        return instanceIntent(c, e).putExtra(EXTRA_SLIM, "true");
    }

    /** The display-only instance intent: minimal launchd hosting the app's scene. */
    static Intent launchDisplayIntent(Context c, IosApps.Entry e) {
        return instanceIntent(c, e).putExtra(EXTRA_DISPLAY, "true");
    }

    /** The frameworks-only instance intent: ikernel boots the app's executable alone. */
    static Intent launchFrameworkIntent(Context c, IosApps.Entry e, String guestExe) {
        return instanceIntent(c, e).putExtra(EXTRA_GUEST_EXE, guestExe);
    }

    /** Whether this device's launcher accepts pinned shortcuts (Android 8+, with a launcher that answers). */
    static boolean pinSupported(Context c) {
        if (Build.VERSION.SDK_INT < 26) return false;
        ShortcutManager manager = c.getSystemService(ShortcutManager.class);
        return manager != null && manager.isRequestPinShortcutSupported();
    }

    /**
     * Pins `e` on the Android home screen (the launcher asks first, as for any app).
     * The bundle's own PNG icon when it decodes, else the app's icon: a shortcut is only
     * useful when the user can tell the apps apart at a glance.
     */
    static boolean pin(Context c, IosApps.Entry e) {
        if (!pinSupported(c)) return false;
        ShortcutManager manager = c.getSystemService(ShortcutManager.class);
        Icon icon = null;
        if (e.icon != null && e.icon.isFile()) {
            Bitmap bitmap = AppIcons.load(e.icon);
            if (bitmap != null && bitmap.getWidth() > 0 && bitmap.getHeight() > 0) {
                int size = 192;
                if (bitmap.getWidth() != size || bitmap.getHeight() != size)
                    bitmap = Bitmap.createScaledBitmap(bitmap, size, size, true);
                icon = Icon.createWithBitmap(bitmap);
            }
        }
        if (icon == null) icon = Icon.createWithResource(c, R.mipmap.ic_launcher);
        ShortcutInfo info = new ShortcutInfo.Builder(c, "ios-" + e.bundleId)
                .setShortLabel(e.label)
                .setLongLabel(e.label)
                .setIcon(icon)
                .setIntent(instanceIntent(c, e))
                .build();
        return manager.requestPinShortcut(info, null);
    }
}
