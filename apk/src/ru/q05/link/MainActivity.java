package ru.q05.link;

import android.app.Activity;
import android.graphics.Bitmap;
import android.graphics.Color;
import android.graphics.Typeface;
import android.os.Bundle;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.widget.Button;
import android.widget.EditText;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import com.google.zxing.BarcodeFormat;
import com.google.zxing.common.BitMatrix;
import com.google.zxing.qrcode.QRCodeWriter;
import com.jcraft.jsch.ChannelExec;
import com.jcraft.jsch.JSch;
import com.jcraft.jsch.Session;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.Base64;

import org.json.JSONObject;

public class MainActivity extends Activity {
    static final String DEFAULT_HOST = BuildConfig.HOST;
    static final String DEFAULT_MQTT_PORT = "9961";
    static final String BOARD = "192.168.100.1";

    private EditText host;
    private EditText mqttPort;
    private EditText publicURL;
    private EditText apn;
    private TextView log;
    private ImageView qr;
    private Button install;
    private Button restore;
    private Button code;
    private Button network;
    private Button networkBack;
    private Button firewallOn;
    private Button firewallOff;
    private Button restart;
    private Button adbOn;
    private Button adbOff;

    /** Same MCU USB switch as q05-activator: property 557921325, mode 1 = ADB, 2 = USB. */
    private static final int PROP_MCU_USB_MODE = 557921325;
    private static final int MODE_ADB = 1;
    private static final int MODE_USB = 2;

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setPadding(48, 48, 48, 48);
        root.setBackgroundColor(Color.rgb(12, 18, 24));

        TextView title = text("АвтоЧан", 28);
        title.setTypeface(Typeface.DEFAULT_BOLD);
        TextView note = text("Подключите автомобиль к сервису и отсканируйте код в приложении.", 16);
        note.setTextColor(Color.rgb(180, 190, 200));
        host = field(DEFAULT_HOST);
        mqttPort = field(DEFAULT_MQTT_PORT);
        publicURL = field("https://" + DEFAULT_HOST);
        mqttPort.setInputType(InputType.TYPE_CLASS_NUMBER);
        install = button("Подключить");
        code = button("Показать код");
        restore = button("Отключить");
        apn = field("internet");
        network = button("Включить мобильную сеть");
        networkBack = button("Вернуть заводскую сеть");
        firewallOn = button("Запретить интернет блокам");
        firewallOff = button("Разрешить интернет блокам");
        restart = button("Перезапустить q05-link");
        adbOn = button("Включить ADB");
        adbOff = button("Выключить ADB");
        TextView warn = text("Код только для вас. Кто его отсканирует, получит доступ к машине.", 18);
        warn.setTextColor(Color.rgb(255, 120, 100));
        warn.setTypeface(Typeface.DEFAULT_BOLD);
        qr = new ImageView(this);
        log = text("", 14);
        log.setTextColor(Color.rgb(160, 176, 190));

        TextView credit = text("by PavelAravin", 12);
        credit.setTextColor(Color.rgb(100, 120, 140));
        credit.setGravity(Gravity.CENTER_HORIZONTAL);
        LinearLayout.LayoutParams creditLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        creditLp.topMargin = 32;
        credit.setLayoutParams(creditLp);

        root.addView(title);
        root.addView(note);
        root.addView(label("Сервер"));
        root.addView(host);
        root.addView(label("Порт"));
        root.addView(mqttPort);
        root.addView(label("Адрес страницы"));
        root.addView(publicURL);
        root.addView(install);
        root.addView(code);
        root.addView(restore);
        root.addView(restart);
        root.addView(label("Точка доступа"));
        root.addView(apn);
        root.addView(network);
        root.addView(networkBack);
        root.addView(firewallOn);
        root.addView(firewallOff);
        root.addView(adbOn);
        root.addView(adbOff);
        root.addView(warn);
        root.addView(qr);
        root.addView(log);
        root.addView(credit);
        ScrollView page = new ScrollView(this);
        page.setFillViewport(true);
        page.addView(root);
        setContentView(page);

        install.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { runInstall(false); }
        });
        code.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { showCode(); }
        });
        restore.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { runInstall(true); }
        });
        restart.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { restartLink(); }
        });
        network.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { runNetwork(false); }
        });
        networkBack.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { runNetwork(true); }
        });
        firewallOn.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { runFirewall(true); }
        });
        firewallOff.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { runFirewall(false); }
        });
        adbOn.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { setAdb(true); }
        });
        adbOff.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { setAdb(false); }
        });
    }

    private void setAdb(boolean open) {
        say(open ? "Включаю ADB…" : "Выключаю ADB…");
        say(setMcuUsbMode(open ? MODE_ADB : MODE_USB));
    }

    private String setMcuUsbMode(int mode) {
        Object car = null;
        try {
            Class<?> carClass = Class.forName("android.car.Car");
            car = carClass.getMethod("createCar", android.content.Context.class).invoke(null, getApplicationContext());
            if (car == null) {
                return "Car service недоступен";
            }
            Object manager = carClass.getMethod("getCarManager", String.class).invoke(car, "property");
            if (manager == null) {
                return "CarPropertyManager недоступен";
            }
            Integer[] value = new Integer[]{Integer.valueOf(0), Integer.valueOf(mode)};
            manager.getClass().getMethod(
                    "setProperty",
                    Class.class,
                    int.class,
                    int.class,
                    Object.class
            ).invoke(manager, value.getClass(), PROP_MCU_USB_MODE, 0, value);
            return mode == MODE_ADB ? "ADB открыт, MCU mode = 1" : "ADB закрыт, MCU mode = 2";
        } catch (Throwable e) {
            Throwable cause = e.getCause() != null ? e.getCause() : e;
            String msg = cause.getMessage();
            if (msg == null || msg.trim().isEmpty()) {
                msg = cause.getClass().getSimpleName();
            }
            return "Не удалось: " + msg;
        } finally {
            if (car != null) {
                try {
                    car.getClass().getMethod("disconnect").invoke(car);
                } catch (Throwable ignored) {
                }
            }
        }
    }

    private void runInstall(final boolean back) {
        final String server = host.getText().toString().trim();
        final String mqtt = mqttPort.getText().toString().trim();
        final String page = publicURL.getText().toString().trim();
        if (!back && (server.isEmpty() || server.equals("q05.example") || mqtt.isEmpty())) {
            say("Укажите адрес сервера.");
            return;
        }
        setBusy(true);
        clearLog();
        say(back ? "Отключаю…" : "Подключаю…");
        new Thread(new Runnable() {
            public void run() {
                try {
                    if (back) {
                        say("Запускаю откат на плате…");
                        sayLines(exec("test -x /tbox/oemdata/q05/q05-link && /tbox/oemdata/q05/q05-link restore", null));
                        say("Машина снова на заводском подключении.");
                    } else {
                        say("Копирую сервис…");
                        upload("q05-link", "/tbox/oemdata/q05/q05-link");
                        say("Копирую CA…");
                        upload("ca.crt", "/tbox/oemdata/q05/ca.crt");
                        say("Копирую клиент…");
                        upload("wttspClient", "/tbox/oemdata/q05/wttspClient");
                        say("Устанавливаю на плате…");
                        sayLines(exec("chmod 755 /tbox/oemdata/q05/q05-link && /tbox/oemdata/q05/q05-link install --host " + shellQuote(server) + " --mqtt-port " + shellQuote(mqtt) + " --ca /tbox/oemdata/q05/ca.crt", null));
                        say("Готовлю код…");
                        showCodeBody(server, page);
                        say("Готово. Отсканируйте код в приложении.");
                    }
                } catch (Exception e) {
                    say(friendlyError(e));
                } finally {
                    setBusy(false);
                }
            }
        }).start();
    }

    private void runNetwork(final boolean back) {
        final String name = apn.getText().toString().trim();
        if (!back && name.isEmpty()) {
            say("Укажите точку доступа.");
            return;
        }
        setBusy(true);
        clearLog();
        say(back ? "Возвращаю сеть…" : "Включаю сеть…");
        new Thread(new Runnable() {
            public void run() {
                try {
                    say("Копирую сервис…");
                    upload("q05-link", "/tbox/oemdata/q05/q05-link");
                    String command = back
                            ? "chmod 755 /tbox/oemdata/q05/q05-link && /tbox/oemdata/q05/q05-link net --restore"
                            : "chmod 755 /tbox/oemdata/q05/q05-link && /tbox/oemdata/q05/q05-link net --apn " + shellQuote(name);
                    sayLines(exec(command, null));
                    say(back ? "Заводская сеть восстановлена." : "Сеть готова.");
                } catch (Exception e) {
                    say(friendlyError(e));
                } finally {
                    setBusy(false);
                }
            }
        }).start();
    }

    private void restartLink() {
        setBusy(true);
        clearLog();
        say("Перезапускаю q05-link…");
        new Thread(new Runnable() {
            public void run() {
                try {
                    sayLines(exec("systemctl restart q05-link.service", null));
                    say("q05-link перезапущен.");
                } catch (Exception e) {
                    say(friendlyError(e));
                } finally {
                    setBusy(false);
                }
            }
        }).start();
    }

    private void runFirewall(final boolean enable) {
        setBusy(true);
        clearLog();
        say(enable ? "Запрещаю интернет блокам…" : "Разрешаю интернет блокам…");
        new Thread(new Runnable() {
            public void run() {
                try {
                    upload("q05-link", "/tbox/oemdata/q05/q05-link");
                    sayLines(exec("chmod 755 /tbox/oemdata/q05/q05-link && /tbox/oemdata/q05/q05-link firewall " + (enable ? "--enable" : "--disable"), null));
                } catch (Exception e) {
                    say(friendlyError(e));
                } finally {
                    setBusy(false);
                }
            }
        }).start();
    }

    private void showCode() {
        final String server = host.getText().toString().trim();
        final String page = publicURL.getText().toString().trim();
        setBusy(true);
        say("Готовлю код…");
        new Thread(new Runnable() {
            public void run() {
                try {
                    showCodeBody(server, page);
                    say("Отсканируйте код в приложении.");
                } catch (Exception e) {
                    say(friendlyError(e));
                } finally {
                    setBusy(false);
                }
            }
        }).start();
    }

    private static String friendlyError(Exception e) {
        String msg = e.getMessage();
        if (msg == null || msg.trim().isEmpty()) {
            return "Не удалось выполнить. Попробуйте ещё раз.";
        }
        msg = msg.trim();
        if (msg.length() > 180) {
            msg = msg.substring(0, 177) + "…";
        }
        return "Не удалось: " + msg;
    }

    private void setBusy(final boolean busy) {
        runOnUiThread(new Runnable() {
            public void run() {
                install.setEnabled(!busy);
                restore.setEnabled(!busy);
                restart.setEnabled(!busy);
                code.setEnabled(!busy);
                network.setEnabled(!busy);
                networkBack.setEnabled(!busy);
                firewallOn.setEnabled(!busy);
                firewallOff.setEnabled(!busy);
                adbOn.setEnabled(!busy);
                adbOff.setEnabled(!busy);
            }
        });
    }

    private void showCodeBody(String server, String page) throws Exception {
        String base = pageURL(server, page);
        String fp = fingerprintOf(exec("/tbox/oemdata/q05/q05-link fingerprint", null));
        draw(base + "/pair/" + fp);
    }

    private static String pageURL(String server, String page) throws Exception {
        String raw = page == null ? "" : page.trim();
        if (raw.isEmpty()) {
            if (server == null || server.isEmpty() || server.equals("q05.example")) {
                throw new Exception("Укажи адрес страницы");
            }
            raw = "http://" + server + ":9962";
        }
        while (raw.endsWith("/")) raw = raw.substring(0, raw.length() - 1);
        return raw;
    }

    private static String fingerprintOf(String text) throws Exception {
        for (String line : text.split("\\s+")) {
            if (line.matches("[0-9a-fA-F]{64}")) return line.toLowerCase();
        }
        throw new Exception("отпечаток не прочитан");
    }

    private String enroll(String base, String fp) throws Exception {
        HttpURLConnection conn = (HttpURLConnection) new URL(base + "/v1/enroll").openConnection();
        conn.setConnectTimeout(20000);
        conn.setReadTimeout(20000);
        conn.setRequestMethod("POST");
        conn.setDoOutput(true);
        conn.setRequestProperty("Content-Type", "application/json");
        byte[] body = ("{\"fingerprint\":\"" + fp + "\"}").getBytes(StandardCharsets.UTF_8);
        conn.getOutputStream().write(body);
        int status = conn.getResponseCode();
        InputStream in = status >= 400 ? conn.getErrorStream() : conn.getInputStream();
        String text = new String(readStream(in), StandardCharsets.UTF_8);
        if (status != 200) throw new Exception(text);
        return new JSONObject(text).getString("url");
    }

    private byte[] readStream(InputStream in) throws Exception {
        if (in == null) return new byte[0];
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        byte[] buf = new byte[4096];
        int n;
        while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
        in.close();
        return out.toByteArray();
    }

    private void draw(final String url) throws Exception {
        BitMatrix matrix = new QRCodeWriter().encode(url, BarcodeFormat.QR_CODE, 512, 512);
        final Bitmap bmp = Bitmap.createBitmap(512, 512, Bitmap.Config.RGB_565);
        for (int y = 0; y < 512; y++) {
            for (int x = 0; x < 512; x++) {
                bmp.setPixel(x, y, matrix.get(x, y) ? Color.BLACK : Color.WHITE);
            }
        }
        runOnUiThread(new Runnable() {
            public void run() { qr.setImageBitmap(bmp); }
        });
    }

    private void upload(String asset, String remote) throws Exception {
        byte[] raw = readAsset(asset);
        String b64 = Base64.getMimeEncoder(76, new byte[]{'\n'}).encodeToString(raw);
        exec("mkdir -p /tbox/oemdata/q05 && base64 -d > " + remote + ".new && mv -f " + remote + ".new " + remote, b64.getBytes(StandardCharsets.US_ASCII));
    }

    private byte[] readAsset(String name) throws Exception {
        InputStream in = getAssets().open(name);
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        byte[] buf = new byte[8192];
        int n;
        while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
        in.close();
        return out.toByteArray();
    }

    private String exec(String command, byte[] stdin) throws Exception {
        JSch jsch = new JSch();
        Session session = jsch.getSession("root", BOARD, 22);
        session.setPassword("");
        session.setConfig("StrictHostKeyChecking", "no");
        session.connect(20000);
        try {
            ChannelExec channel = (ChannelExec) session.openChannel("exec");
            channel.setCommand(command);
            ByteArrayOutputStream err = new ByteArrayOutputStream();
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            channel.setErrStream(err);
            channel.setOutputStream(out);
            if (stdin != null) channel.setInputStream(new ByteArrayInputStream(stdin));
            channel.connect(20000);
            while (!channel.isClosed()) Thread.sleep(100);
            int code = channel.getExitStatus();
            String text = (out.toString() + err.toString()).trim();
            channel.disconnect();
            if (code != 0) throw new Exception(text.isEmpty() ? "команда завершилась с кодом " + code : text);
            return text;
        } finally {
            session.disconnect();
        }
    }

    private static String shellQuote(String s) {
        return "'" + s.replace("'", "'\\''") + "'";
    }

    private void clearLog() {
        runOnUiThread(new Runnable() {
            public void run() {
                log.setText("");
            }
        });
    }

    private void sayLines(String text) {
        if (text == null) return;
        text = text.trim();
        if (text.isEmpty()) return;
        for (String line : text.split("\\r?\\n")) {
            line = line.trim();
            if (!line.isEmpty()) say(line);
        }
    }

    private void say(final String line) {
        runOnUiThread(new Runnable() {
            public void run() {
                log.setText(log.getText() + line + "\n");
            }
        });
    }

    private TextView text(String value, int sp) {
        TextView view = new TextView(this);
        view.setText(value);
        view.setTextColor(Color.WHITE);
        view.setTextSize(sp);
        view.setPadding(0, 12, 0, 12);
        return view;
    }

    private TextView label(String value) {
        TextView view = text(value, 13);
        view.setTextColor(Color.rgb(160, 176, 190));
        return view;
    }

    private EditText field(String value) {
        EditText view = new EditText(this);
        view.setText(value);
        view.setTextColor(Color.WHITE);
        view.setBackgroundColor(Color.rgb(20, 28, 38));
        view.setPadding(24, 20, 24, 20);
        return view;
    }

    private Button button(String value) {
        Button view = new Button(this);
        view.setText(value);
        view.setAllCaps(false);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        lp.topMargin = 16;
        view.setLayoutParams(lp);
        view.setGravity(Gravity.CENTER);
        return view;
    }
}
