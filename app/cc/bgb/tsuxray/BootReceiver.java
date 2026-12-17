package cc.bgb.tsuxray;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.net.VpnService;
import android.os.Build;

public class BootReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context context, Intent intent) {
        if (intent == null || !Intent.ACTION_BOOT_COMPLETED.equals(intent.getAction())) {
            return;
        }
        // 先恢复落盘日志, 本接收器的日志行也要落盘 (init 幂等)。
        LogBus.init(context);
        SharedPreferences prefs = context.getSharedPreferences("cfg", Context.MODE_PRIVATE);
        // 默认关。只有用户在设置里打开、且关机前处于期望运行状态才拉起。
        if (!prefs.getBoolean("bootStart", false)
                || !prefs.getBoolean("runtimeDesired", false)) {
            return;
        }
        boolean tun = prefs.getBoolean("runtimeTun", true);
        if (tun && VpnService.prepare(context) != null) {
            // VPN 未授权时系统不允许后台弹窗授权, 只能等用户打开 App 手动启动。
            LogBus.add("开机自启跳过: VPN 未授权, 请打开 TsuXray 手动启动");
            return;
        }
        Intent i = new Intent(context, CoreService.class);
        i.setAction(CoreService.ACTION_START);
        i.putExtra("tun", tun);
        i.putExtra("port", prefs.getInt("runtimePort", 1080));
        i.putExtra("bypass", prefs.getString("runtimeBypass", ""));
        i.putExtra("appMode", prefs.getInt("runtimeAppMode", 0));
        i.putExtra("noYamabiko", prefs.getBoolean("runtimeNoYamabiko", false));
        i.putExtra("integrated", prefs.getBoolean("runtimeIntegrated",
                !prefs.getBoolean("runtimeNoYamabiko", false) && tun));
        try {
            if (Build.VERSION.SDK_INT >= 26) context.startForegroundService(i);
            else context.startService(i);
            LogBus.add("开机自启: 已拉起核心");
        } catch (Exception e) {
            // 部分 ROM/Android 版本限制后台启动前台服务; 还需系统里给
            // 自启动/后台无限制权限, 否则只能手动打开 App。
            LogBus.add("开机自启失败: " + e);
        }
    }
}
