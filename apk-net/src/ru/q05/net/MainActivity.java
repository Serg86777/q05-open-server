package ru.q05.net;

import android.app.Activity;
import android.graphics.Color;
import android.graphics.Typeface;
import android.os.Bundle;
import android.text.Editable;
import android.text.TextWatcher;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.AdapterView;
import android.widget.ArrayAdapter;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.Spinner;
import android.widget.TextView;

import com.jcraft.jsch.ChannelExec;
import com.jcraft.jsch.JSch;
import com.jcraft.jsch.Session;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.Base64;

/** Network APN + MCU ADB switch only. No remote control, QR, or cloud install. */
public class MainActivity extends Activity {
    static final String BOARD = "192.168.100.1";

    private static final class Operator {
        final String name;
        final String apn; // null = custom, type freely

        Operator(String name, String apn) {
            this.name = name;
            this.apn = apn;
        }

        public String toString() {
            return name;
        }
    }

    private static final Operator[] OPERATORS = {
            new Operator("МТС", "internet.mts.ru"),
            new Operator("Билайн", "internet.beeline.ru"),
            new Operator("МегаФон", "internet"),
            new Operator("Tele2", "internet.tele2.ru"),
            new Operator("Yota", "internet"),
            new Operator("Свой", null),
    };

    private Spinner operator;
    private EditText apn;
    private TextView log;
    private Button network;
    private Button networkBack;
    private Button adbOn;
    private Button adbOff;
    private boolean applyingOperator;

    /** Same MCU USB switch as the full installer: property 557921325, mode 1 = ADB, 2 = USB. */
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

        TextView title = text("АвтоЧан сеть", 28);
        title.setTypeface(Typeface.DEFAULT_BOLD);
        TextView note = text("Мобильная сеть TBOX и ADB на USB. Удалённое управление сюда не входит.", 16);
        note.setTextColor(Color.rgb(180, 190, 200));
        operator = operatorSpinner();
        apn = field(OPERATORS[0].apn);
        network = button("Включить мобильную сеть");
        networkBack = button("Вернуть заводскую сеть");
        adbOn = button("Включить ADB");
        adbOff = button("Выключить ADB");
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
        root.addView(label("Оператор"));
        root.addView(operator);
        root.addView(label("Точка доступа"));
        root.addView(apn);
        root.addView(network);
        root.addView(networkBack);
        root.addView(adbOn);
        root.addView(adbOff);
        root.addView(log);
        root.addView(credit);
        ScrollView page = new ScrollView(this);
        page.setFillViewport(true);
        page.addView(root);
        setContentView(page);

        operator.setOnItemSelectedListener(new AdapterView.OnItemSelectedListener() {
            public void onItemSelected(AdapterView<?> parent, View view, int position, long id) {
                applyOperator(OPERATORS[position]);
            }

            public void onNothingSelected(AdapterView<?> parent) {
            }
        });
        apn.addTextChangedListener(new TextWatcher() {
            public void beforeTextChanged(CharSequence s, int start, int count, int after) {
            }

            public void onTextChanged(CharSequence s, int start, int before, int count) {
            }

            public void afterTextChanged(Editable s) {
                if (applyingOperator) return;
                Operator current = (Operator) operator.getSelectedItem();
                if (current != null && current.apn != null && !current.apn.equals(s.toString().trim())) {
                    operator.setSelection(OPERATORS.length - 1);
                }
            }
        });
        network.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { runNetwork(false); }
        });
        networkBack.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { runNetwork(true); }
        });
        adbOn.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { setAdb(true); }
        });
        adbOff.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { setAdb(false); }
        });
    }

    private void applyOperator(Operator op) {
        if (op.apn == null) return;
        applyingOperator = true;
        try {
            apn.setText(op.apn);
        } finally {
            applyingOperator = false;
        }
    }

    private Spinner operatorSpinner() {
        Spinner view = new Spinner(this);
        ArrayAdapter<Operator> adapter = new ArrayAdapter<Operator>(this, android.R.layout.simple_spinner_item, OPERATORS) {
            public View getView(int position, View convertView, ViewGroup parent) {
                TextView item = (TextView) super.getView(position, convertView, parent);
                styleSpinnerText(item);
                return item;
            }

            public View getDropDownView(int position, View convertView, ViewGroup parent) {
                TextView item = (TextView) super.getDropDownView(position, convertView, parent);
                styleSpinnerText(item);
                item.setBackgroundColor(Color.rgb(20, 28, 38));
                return item;
            }
        };
        adapter.setDropDownViewResource(android.R.layout.simple_spinner_dropdown_item);
        view.setAdapter(adapter);
        view.setBackgroundColor(Color.rgb(20, 28, 38));
        view.setPadding(24, 20, 24, 20);
        return view;
    }

    private static void styleSpinnerText(TextView item) {
        item.setTextColor(Color.WHITE);
        item.setTextSize(16);
        item.setPadding(24, 20, 24, 20);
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
                network.setEnabled(!busy);
                networkBack.setEnabled(!busy);
                adbOn.setEnabled(!busy);
                adbOff.setEnabled(!busy);
            }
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
