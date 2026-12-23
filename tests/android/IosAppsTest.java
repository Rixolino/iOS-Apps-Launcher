// SPDX-License-Identifier: GPL-3.0-or-later
package dev.idroid.panel;

import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;

/** IosApps.scan/instantiate on a fixture guest root: built-ins, IPA apps, a duplicate and rejects. */
public final class IosAppsTest {
    static void check(boolean ok) { if (!ok) throw new AssertionError(); }

    static void write(File f, String data) throws Exception {
        Files.createDirectories(f.getParentFile().toPath());
        Files.write(f.toPath(), data.getBytes(StandardCharsets.UTF_8));
    }

    static void app(Path root, String path, String bundle, String exe, String display) throws Exception {
        File dir = root.resolve(path).toFile();
        StringBuilder plist = new StringBuilder("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"
                + "<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" "
                + "\"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n<plist version=\"1.0\">\n<dict>\n");
        if (bundle != null) plist.append("<key>CFBundleIdentifier</key>\n<string>").append(bundle).append("</string>\n");
        if (exe != null) plist.append("<key>CFBundleExecutable</key>\n<string>").append(exe).append("</string>\n");
        if (display != null) plist.append("<key>CFBundleDisplayName</key>\n<string>").append(display).append("</string>\n");
        plist.append("</dict>\n</plist>\n");
        write(new File(dir, "Info.plist"), plist.toString());
        if (exe != null) write(new File(dir, exe), "MACHO");
    }

    public static void main(String[] args) throws Exception {
        Path root = Files.createTempDirectory("iosapps");
        // Built-in (firmware) app, with an icon larger name than a plain one.
        app(root, "Applications/Preferences.app", "com.apple.Preferences", "Preferences", "Settings");
        write(root.resolve("Applications/Preferences.app/AppIcon60x60@3x.png").toFile(), "png");
        write(root.resolve("Applications/Preferences.app/Icon.png").toFile(), "pngpngpng");
        // An app installed from an IPA (bundle container) and a rootless one.
        app(root, "private/var/containers/Bundle/Application/UUU/MyApp.app", "com.example.myapp", "MyApp", null);
        app(root, "private/var/jb/Applications/Tweak.app", "com.example.tweak", "Tweak", "Tweak");
        // The same bundle as a built-in: the built-in wins, listed once.
        app(root, "private/var/containers/Bundle/Application/VVV/Preferences.app", "com.apple.Preferences", "Preferences", "Copy");
        // Not launchable: missing executable, missing bundle ID, not a .app directory.
        app(root, "Applications/Broken.app", "com.apple.broken", "Broken", null);
        Files.delete(root.resolve("Applications/Broken.app/Broken"));
        app(root, "Applications/NoId.app", null, "NoId", null);
        write(root.resolve("Applications/NotAnApp/Info.plist").toFile(), "<plist/>");

        List<IosApps.Entry> apps = IosApps.scan(root.toFile());
        check(apps.size() == 3);
        // User apps first, then built-ins, each by label.
        check(apps.get(0).bundleId.equals("com.example.myapp") && !apps.get(0).builtin);
        check(apps.get(0).label.equals("MyApp"));  // CFBundleName absent: the .app name
        check(apps.get(1).bundleId.equals("com.example.tweak") && apps.get(1).label.equals("Tweak"));
        check(apps.get(2).bundleId.equals("com.apple.Preferences") && apps.get(2).builtin);
        check(apps.get(2).label.equals("Settings"));
        check(apps.get(2).icon != null && apps.get(2).icon.getName().startsWith("AppIcon"));
        // Frameworks-only paths: the guest executable of a built-in and of an IPA app.
        check("/Applications/Preferences.app/Preferences".equals(apps.get(2).guestExecutable(root.toFile())));
        check(("/private/var/containers/Bundle/Application/UUU/MyApp.app/MyApp")
                .equals(apps.get(0).guestExecutable(root.toFile())));
        check(apps.get(2).guestExecutable(new File("/elsewhere")) == null);

        check(IosApps.validBundleId("com.example.myapp"));
        check(!IosApps.validBundleId(""));
        check(!IosApps.validBundleId("com/example"));
        check(!IosApps.validBundleId(".com.example"));
        check(!IosApps.validBundleId(null));

        File home = Files.createTempDirectory("ioshome").toFile();
        check(IosApps.instantiate(home, apps.get(0)));
        check(!IosApps.instantiate(home, apps.get(0)));  // one instance per app
        check(IosApps.instances(home).size() == 1);
        check(IosApps.instances(home).get(0).equals("com.example.myapp"));
        check(new File(home, "containers/com.example.myapp/instance").isFile());
        System.out.println("IosAppsTest OK");
    }
}
