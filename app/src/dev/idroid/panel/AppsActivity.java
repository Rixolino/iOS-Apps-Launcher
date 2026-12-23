// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import android.app.Activity;
import android.graphics.Bitmap;
import android.os.Bundle;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

import java.io.File;
import java.util.List;

/**
 * The iOS apps as their own Android screen (its own task, from the launcher shortcut or
 * Settings): a catalog read straight from the guest root's bundles. Opening this screen
 * boots nothing — IosApps.scan is file reading only — and each row launches its app as a
 * separate Android instance (AppShortcut: its own task, name and icon). Apple's bundles,
 * frameworks and binaries are only read, never altered; what runs for an app is the
 * minimal runtime serving it (full or slim boot, from the row's menu), with no OS
 * desktop in between.
 */
public final class AppsActivity extends Activity {
    private Ui ui;
    private LinearLayout body;
    private File root;

    @Override
    protected void attachBaseContext(android.content.Context base) {
        super.attachBaseContext(AppLanguage.wrap(ThemePrefs.wrap(base)));
    }

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        ui = new Ui(this);
        ScrollView scroll = new ScrollView(this);
        scroll.setBackgroundColor(ui.bg);
        body = new LinearLayout(this);
        body.setOrientation(LinearLayout.VERTICAL);
        body.setPadding(ui.dp(16), ui.dp(16), ui.dp(16), ui.dp(24));
        scroll.addView(body);
        ui.column(body);
        setContentView(scroll);
        TextView title = ui.label(body, getString(R.string.apps_shortcut), 28, ui.textPrimary);
        title.setTypeface(android.graphics.Typeface.create("sans-serif-medium", android.graphics.Typeface.NORMAL));
        if (!Device.current(this).ios()) {
            ui.paragraph(body, getString(R.string.ipa_phone_only));
            return;
        }
        root = new File(Device.current(this).home(this), "root");
        ui.paragraph(body, getString(R.string.apps_loading));
        new Thread(() -> {
            List<IosApps.Entry> apps = IosApps.scan(root);
            runOnUiThread(() -> {
                if (!isFinishing() && !isDestroyed()) show(apps);
            });
        }, "ios apps scan").start();
    }

    private void show(List<IosApps.Entry> apps) {
        body.removeAllViews();
        TextView title = ui.label(body, getString(R.string.apps_shortcut), 28, ui.textPrimary);
        title.setTypeface(android.graphics.Typeface.create("sans-serif-medium", android.graphics.Typeface.NORMAL));
        if (apps.isEmpty()) {
            ui.paragraph(body, getString(R.string.apps_empty));
            return;
        }
        LinearLayout mine = null, builtins = null;
        for (IosApps.Entry e : apps) {
            if (e.builtin) {
                if (builtins == null) builtins = ui.card(body, getString(R.string.apps_builtin));
            } else if (mine == null) mine = ui.card(body, getString(R.string.apps_container));
            row(e.builtin ? builtins : mine, e);
        }
    }

    /** One app: its icon (or a letter tile), its name and bundle ID; tap for its menu. */
    private void row(LinearLayout group, IosApps.Entry e) {
        LinearLayout r = new LinearLayout(this);
        r.setOrientation(LinearLayout.HORIZONTAL);
        r.setGravity(Gravity.CENTER_VERTICAL);
        r.setMinimumHeight(ui.dp(64));
        r.setPadding(ui.dp(16), ui.dp(8), ui.dp(16), ui.dp(8));
        r.setOnClickListener(v -> menu(e));
        r.setOnLongClickListener(v -> { menu(e); return true; });
        ImageView icon = new ImageView(this);
        Bitmap bitmap = e.icon != null && e.icon.isFile()
                ? AppIcons.load(e.icon) : null;
        if (bitmap != null && bitmap.getWidth() > 0) {
            if (bitmap.getWidth() != 96 || bitmap.getHeight() != 96)
                bitmap = Bitmap.createScaledBitmap(bitmap, 96, 96, true);
            icon.setImageBitmap(bitmap);
        } else {
            icon.setImageResource(R.mipmap.ic_launcher);
        }
        icon.setScaleType(ImageView.ScaleType.CENTER_CROP);
        LinearLayout.LayoutParams iconParams = new LinearLayout.LayoutParams(ui.dp(44), ui.dp(44));
        iconParams.rightMargin = ui.dp(12);
        r.addView(icon, iconParams);
        LinearLayout texts = new LinearLayout(this);
        texts.setOrientation(LinearLayout.VERTICAL);
        ui.label(texts, e.label, 17, ui.textPrimary);
        ui.label(texts, e.bundleId, 13, ui.textSecondary);
        r.addView(texts, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1));
        group.addView(r);
    }

    /** Open normally, open slim (minimal runtime), frameworks-only, or pin on the Android home screen. */
    private void menu(IosApps.Entry e) {
        boolean pin = AppShortcut.pinSupported(this);
        boolean framework = e.guestExecutable(root) != null;
        java.util.List<CharSequence> items = new java.util.ArrayList<>();
        items.add(getString(R.string.apps_open));
        items.add(getString(R.string.apps_slim_open));
        items.add(getString(R.string.apps_display_open));
        if (framework) items.add(getString(R.string.apps_framework_open));
        if (pin) items.add(getString(R.string.apps_add_home));
        Dialogs.builder(this)
                .setTitle(e.label)
                .setMessage(e.bundleId + (e.builtin ? "\n" + getString(R.string.apps_builtin_detail) : ""))
                .setNegativeButton(android.R.string.cancel, null)
                .setItems(items.toArray(new CharSequence[0]), (d, i) -> {
                    if (i == 0) open(e, false);
                    else if (i == 1) open(e, true);
                    else if (i == 2) openDisplay(e);
                    else if (framework && i == 3) openFramework(e);
                    else if (!pinInstance(e))
                        Toast.makeText(this, R.string.apps_pin_failed, Toast.LENGTH_LONG).show();
                })
                .show();
    }

    /** Display-only: launchd with backboardd and essentials only, then open the app in its scene. */
    private void openDisplay(IosApps.Entry e) {
        try {
            IosApps.instantiate(Kernel.home(this), e);
        } catch (java.io.IOException ex) {
            android.util.Log.w("iDroid", "Cannot instantiate " + e.bundleId, ex);
        }
        getSharedPreferences("panel", MODE_PRIVATE).edit()
                .putBoolean(SettingsActivity.APPS_DISPLAY, true)
                .putBoolean(SettingsActivity.APPS_SLIM, false).apply();
        startActivity(AppShortcut.launchDisplayIntent(this, e));
    }

    /** Frameworks-only: ikernel boots this app's executable alone (no launchd, no daemons). */
    private void openFramework(IosApps.Entry e) {
        String guestExe = e.guestExecutable(root);
        if (guestExe == null) return;
        try {
            IosApps.instantiate(Kernel.home(this), e);
        } catch (java.io.IOException ex) {
            android.util.Log.w("iDroid", "Cannot instantiate " + e.bundleId, ex);
        }
        startActivity(AppShortcut.launchFrameworkIntent(this, e, guestExe));
    }

    /** Instantiates `e`, then pins it on the Android home screen as its own app. */
    private boolean pinInstance(IosApps.Entry e) {
        try {
            IosApps.instantiate(Kernel.home(this), e);
        } catch (java.io.IOException ex) {
            Toast.makeText(this, R.string.apps_instantiate_failed, Toast.LENGTH_LONG).show();
            return true;  // the failure was already said; no second toast from pin
        }
        return AppShortcut.pin(this, e);
    }

    private void open(IosApps.Entry e, boolean slim) {
        try {
            IosApps.instantiate(Kernel.home(this), e);
        } catch (java.io.IOException ex) {
            android.util.Log.w("iDroid", "Cannot instantiate " + e.bundleId, ex);
        }
        // The slim boot is decided where the boot happens (GuestFiles reads this
        // preference for fwprep job -slim), so a slim open turns it on here.
        if (slim) getSharedPreferences("panel", MODE_PRIVATE).edit()
                .putBoolean(SettingsActivity.APPS_SLIM, true).apply();
        startActivity(slim ? AppShortcut.launchSlimIntent(this, e)
                : AppShortcut.instanceIntent(this, e));
    }

    /** Opens this screen in its own task (Settings > Apps). */
    static void open(android.content.Context c) {
        c.startActivity(new android.content.Intent(c, AppsActivity.class)
                .addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK));
    }
}
