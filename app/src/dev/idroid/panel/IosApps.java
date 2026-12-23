// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * The iOS apps the guest firmware holds, and the container instances made from them.
 * <p>
 * iDroid stays one iOS system (SpringBoard, LaunchServices and the shared Data volume are
 * Apple's, and splitting them would be a second firmware), so an "instance" is an Android-side
 * record for one bundle: {@code <home>/containers/<bundleId>/instance} plus the pinned home-screen
 * shortcut AppShortcut makes from it. Tapping such an entry boots iOS if needed and opens that
 * bundle directly (MainActivity's OPEN_APP, Installer.openApp), instead of landing on the Home
 * Screen. The catalog is every launchable app in the root: the built-ins of the firmware
 * (/Applications, /System/Applications, the App cryptex) and the apps installed from IPAs
 * (/private/var/containers/Bundle/Application, plus rootless /private/var/jb/Applications).
 * Pure Java (no Android), so tests/android/IosAppsTest.java runs it on a JVM.
 */
final class IosApps {
    private IosApps() { }

    /** One launchable .app in the guest root. */
    static final class Entry {
        final String bundleId;
        final String label;
        final File dir;      // the .app bundle, in the guest root
        final String executable;  // CFBundleExecutable: the guest program's name inside the bundle
        final boolean builtin;  // shipped in the firmware, not installed from an IPA
        final File icon;     // the best PNG icon in the bundle root, or null

        Entry(String bundleId, String label, File dir, String executable, boolean builtin, File icon) {
            this.bundleId = bundleId;
            this.label = label;
            this.dir = dir;
            this.executable = executable;
            this.builtin = builtin;
            this.icon = icon;
        }

        /**
         * This app's executable as a guest path ("/Applications/Clock.app/Clock"), for
         * the frameworks-only mode: ikernel boots just this program, no launchd — dyld
         * loads the frameworks from the shared cache inside the app's own process.
         */
        String guestExecutable(File root) {
            try {
                java.nio.file.Path base = root.toPath().toAbsolutePath().normalize();
                java.nio.file.Path bundle = dir.toPath().toAbsolutePath().normalize();
                if (!bundle.startsWith(base)) return null;
                return "/" + base.relativize(bundle).toString().replace('\\', '/') + "/" + executable;
            } catch (RuntimeException e) {
                return null;
            }
        }
    }

    /** Whether `id` may be a bundle identifier (the daemon's rule, guest/installer). */
    static boolean validBundleId(String id) {
        if (id == null || id.isEmpty() || id.length() > 255) return false;
        for (int i = 0; i < id.length(); i++) {
            char c = id.charAt(i);
            boolean ok = (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
                    || (c >= '0' && c <= '9') || c == '.' || c == '-';
            if (!ok) return false;
        }
        return id.charAt(0) != '.' && id.charAt(id.length() - 1) != '.';
    }

    /**
     * Every launchable app in the guest `root`, built-ins first so a bundle present in both
     * (a system app the user also installed) is listed once, as the built-in. Sorted by label,
     * user apps before built-ins within the result the settings page splits into its two cards.
     */
    static List<Entry> scan(File root) {
        Map<String, Entry> byId = new LinkedHashMap<>();
        // Built-in apps of the firmware, in the places fwprep and iOS put them.
        scanDir(new File(root, "Applications"), true, byId);
        scanDir(new File(root, "System/Applications"), true, byId);
        scanDir(new File(root, "System/Applications/Utilities"), true, byId);
        scanDir(new File(root, "System/Cryptexes/App/System/Applications"), true, byId);
        // Apps installed from IPAs, and rootless jailbreak apps.
        File bundles = new File(root, "private/var/containers/Bundle/Application");
        File[] containers = bundles.listFiles();
        if (containers != null) for (File container : containers)
            if (container.isDirectory()) scanDir(container, false, byId);
        scanDir(new File(root, "private/var/jb/Applications"), false, byId);
        List<Entry> out = new ArrayList<>(byId.values());
        out.sort(Comparator.comparingInt((Entry e) -> e.builtin ? 1 : 0)
                .thenComparing(e -> e.label, String.CASE_INSENSITIVE_ORDER)
                .thenComparing(e -> e.bundleId));
        return out;
    }

    private static void scanDir(File dir, boolean builtin, Map<String, Entry> byId) {
        File[] apps = dir.listFiles();
        if (apps == null) return;
        for (File app : apps) {
            if (!app.isDirectory() || !app.getName().endsWith(".app")) continue;
            Entry e = entry(app, builtin);
            if (e != null) byId.putIfAbsent(e.bundleId, e);
        }
    }

    private static Entry entry(File app, boolean builtin) {
        Map<String, String> info = IpaPayload.infoPlist(app);
        if (info == null) return null;
        String id = info.get("CFBundleIdentifier");
        String exe = info.get("CFBundleExecutable");
        if (!validBundleId(id)) return null;
        if (exe == null || exe.isEmpty() || exe.equals(".") || exe.equals("..")
                || exe.indexOf('/') >= 0) return null;
        File binary = new File(app, exe);
        if (!binary.isFile() || binary.length() == 0) return null;
        String label = info.get("CFBundleDisplayName");
        if (label == null || label.isEmpty()) label = info.get("CFBundleName");
        if (label == null || label.isEmpty()) {
            String name = app.getName();
            label = name.substring(0, name.length() - ".app".length());
        }
        return new Entry(id, label, app, exe, builtin, icon(app));
    }

    /** The bundle root's likeliest app icon: an AppIcon PNG over an Icon one, the largest of its kind. */
    private static File icon(File app) {
        File[] files = app.listFiles();
        if (files == null) return null;
        File best = null;
        int bestScore = -1;
        for (File f : files) {
            if (!f.isFile()) continue;
            String lower = f.getName().toLowerCase(java.util.Locale.US);
            if (!lower.endsWith(".png")) continue;
            int score = lower.contains("appicon") ? 2 : lower.contains("icon") ? 1 : -1;
            if (score < 0) continue;
            if (score > bestScore || (score == bestScore && best != null && f.length() > best.length())) {
                best = f;
                bestScore = score;
            }
        }
        return best;
    }

    // ---- Container instances: one record per app the user instantiates (Settings > Apps). ----

    /** The directory of `bundleId`'s container instance under the device `home`. */
    static File instanceDir(File home, String bundleId) {
        return new File(new File(home, "containers"), sanitize(bundleId));
    }

    private static String sanitize(String bundleId) {
        StringBuilder clean = new StringBuilder(bundleId.length());
        for (int i = 0; i < bundleId.length(); i++) {
            char c = bundleId.charAt(i);
            boolean ok = (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
                    || (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '_';
            clean.append(ok ? c : '_');
        }
        return clean.toString();
    }

    /**
     * Makes (or refreshes) the container instance for `e` under `home`: its record names the
     * bundle, its label, whether it is built-in and where in the root it lives. Returns whether
     * the instance is new: instantiating the same app twice keeps the one instance (and the
     * home-screen shortcut pinned for it) rather than stacking copies.
     */
    static boolean instantiate(File home, Entry e) throws IOException {
        File dir = instanceDir(home, e.bundleId);
        File record = new File(dir, "instance");
        boolean existed = record.isFile() && record.length() > 0;
        if (!dir.isDirectory() && !dir.mkdirs()) throw new IOException("Cannot create container " + dir);
        if (existed) return false;
        String body = "bundle=" + e.bundleId + "\nlabel=" + e.label + "\nbuiltin=" + e.builtin
                + "\napp=" + e.dir.getPath() + "\ncreated=" + System.currentTimeMillis() + "\n";
        File fresh = new File(dir, "instance.new");
        try (FileOutputStream out = new FileOutputStream(fresh)) {
            out.write(body.getBytes(StandardCharsets.UTF_8));
        }
        if (!fresh.renameTo(record)) {
            fresh.delete();
            throw new IOException("Cannot keep container " + record);
        }
        return true;
    }

    /** The bundle identifiers of every container instance under `home`, sorted. */
    static List<String> instances(File home) {
        List<String> out = new ArrayList<>();
        File[] dirs = new File(home, "containers").listFiles();
        if (dirs != null) for (File dir : dirs) {
            File record = new File(dir, "instance");
            if (!record.isFile()) continue;
            try {
                for (String line : Files.readAllLines(record.toPath(), StandardCharsets.UTF_8))
                    if (line.startsWith("bundle=")) {
                        out.add(line.substring("bundle=".length()));
                        break;
                    }
            } catch (IOException ignored) {
                // An unreadable record is not an instance anyone can pin or open by name.
            }
        }
        out.sort(String.CASE_INSENSITIVE_ORDER);
        return out;
    }
}
