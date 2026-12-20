using System;
using System.IO;
using System.Reflection;
using HarmonyLib;

// Doorstop invokes static void Doorstop.Entrypoint.Start() at game boot.
namespace Doorstop
{
    public static class Entrypoint
    {
        public static void Start()
        {
            try { DSFakes.Boot.Init(); }
            catch (Exception e) { DSFakes.Boot.Log("init fail: " + e); }
        }
    }
}

namespace DSFakes
{
    // Makes this process look like a separate machine - like Wine, where
    // hardware-identity queries get synthesized answers instead of the real
    // hardware. Values come from env vars set by the launcher per group.
    public static class Boot
    {
        static readonly string Dir = AppDomain.CurrentDomain.BaseDirectory;
        internal static readonly string HWID = Env("DS_HWID", "11111111-2222-3333-4444-555555555555");
        internal static readonly string MAC  = Env("DS_MAC",  "02:00:00:00:00:01");
        internal static readonly string KEY  = Env("DS_KEY",  "DSV00|" + HWID);
        // DS_NOID=1 = full Wine parity: no hwid, no MAC -> FlagNoId +
        // "noid" detail, server has nothing to count as one machine.
        internal static readonly bool NOID = Env("DS_NOID", "") == "1";
        static Harmony H;

        static string Env(string n, string d)
        {
            var v = Environment.GetEnvironmentVariable(n);
            return string.IsNullOrEmpty(v) ? d : v;
        }

        public static void Log(string s)
        {
            try { File.AppendAllText(Path.Combine(Dir, "dsfakes.log"),
                "[" + DateTime.Now.ToString("HH:mm:ss") + "] " + s + "\n"); } catch { }
        }

        public static void Init()
        {
            H = new Harmony("ds.fakes");
            PatchSystemInfo();
            PatchNetworkInterfaces();
            // Assembly-CSharp is often already loaded when Doorstop runs -
            // patch it now AND on future loads.
            PatchFingerprint();
            AppDomain.CurrentDomain.AssemblyLoad += OnAssemblyLoaded;
            Log("ready hwid=" + (NOID ? "<noid>" : HWID) + " mac=" + (NOID ? "<noid>" : MAC) + " key=" + KEY);
        }

        // DarkMobile.ClientFingerprint is what the server actually counts.
        // Wine passes its machine cap because every probe there returns
        // nothing: empty detail string + no device list. Skip WindowsProbe
        // so this window reports the same empty detail.
        static void PatchFingerprint()
        {
            try
            {
                var t = AccessTools.TypeByName("DarkMobile.ClientFingerprint");
                if (t == null)
                {
                    Log("ClientFingerprint not loaded yet");
                    return;
                }
                var probe = AccessTools.Method(t, "WindowsProbe");
                if (probe != null)
                    H.Patch(probe, prefix: new HarmonyMethod(typeof(P), nameof(P.Skip)));
                var det = AccessTools.PropertyGetter(t, "Detail");
                if (det != null)
                    H.Patch(det, postfix: new HarmonyMethod(typeof(P), nameof(P.EmptyStr)));
                var devid = AccessTools.TypeByName("DarkMobile.DeviceId");
                var mac = devid == null ? null : AccessTools.PropertyGetter(devid, "Mac");
                if (mac != null)
                    H.Patch(mac, postfix: new HarmonyMethod(typeof(P), nameof(P.Mac)));
                // Log exactly what each window sends so we can compare with
                // the server's reason - no more digging the shared Player.log.
                var msg = AccessTools.Method(t, "Message");
                if (msg != null)
                    H.Patch(msg, postfix: new HarmonyMethod(typeof(P), nameof(P.DumpMsg)));
                Log("hooked ClientFingerprint: probe=" + (probe != null) +
                    " detail=" + (det != null) + " mac=" + (mac != null) +
                    " msg=" + (msg != null));
            }
            catch (Exception e) { Log("fingerprint patch fail: " + e.Message); }
        }

        static bool siPatched;

        // UnityEngine.SystemInfo.deviceUniqueIdentifier -> our fake hwid
        static void PatchSystemInfo()
        {
            if (siPatched) return;
            try
            {
                var t = AccessTools.TypeByName("UnityEngine.SystemInfo");
                var m = t == null ? null : AccessTools.PropertyGetter(t, "deviceUniqueIdentifier");
                if (m != null)
                {
                    H.Patch(m, postfix: new HarmonyMethod(typeof(P), nameof(P.Guid)));
                    siPatched = true;
                    Log("hooked SystemInfo.deviceUniqueIdentifier");
                }
            }
            catch (Exception e) { Log("SystemInfo patch fail: " + e.Message); }
        }

        // No network adapters -> game enumerates nothing, like Wine.
        static void PatchNetworkInterfaces()
        {
            try
            {
                var m = AccessTools.Method(
                    typeof(System.Net.NetworkInformation.NetworkInterface),
                    "GetAllNetworkInterfaces");
                if (m != null)
                {
                    H.Patch(m, postfix: new HarmonyMethod(typeof(P), nameof(P.NoIfs)));
                    Log("hooked GetAllNetworkInterfaces");
                }
            }
            catch (Exception e) { Log("NetworkInterface patch fail: " + e.Message); }
        }

        // Patch string members on game types that feed the client
        // fingerprint once Assembly-CSharp finishes loading.
        static void OnAssemblyLoaded(object sender, AssemblyLoadEventArgs e)
        {
            try
            {
                var name = e.LoadedAssembly.GetName().Name;
                if (name.StartsWith("UnityEngine"))
                    PatchSystemInfo();
                if (!name.Contains("Assembly-CSharp"))
                    return;
                PatchFingerprint();
                foreach (var t in e.LoadedAssembly.GetTypes())
                {
                    foreach (var p in t.GetProperties(
                        BindingFlags.Public | BindingFlags.NonPublic |
                        BindingFlags.Static | BindingFlags.Instance))
                    {
                        if (p.PropertyType != typeof(string) || !p.CanRead)
                            continue;
                        var n = p.Name.ToLowerInvariant();
                        HarmonyMethod post = null;
                        if (n.Contains("fingerprint") || n.Contains("clientkey"))
                            post = new HarmonyMethod(typeof(P), nameof(P.Key));
                        else if (n == "devicemac" || n == "mac")
                            post = new HarmonyMethod(typeof(P), nameof(P.Mac));
                        else if (n == "deviceid" || n == "deviceguid" || n == "hwid")
                            post = new HarmonyMethod(typeof(P), nameof(P.Guid));
                        var g = p.GetGetMethod(true);
                        if (post != null && g != null)
                        {
                            try { H.Patch(g, postfix: post); Log("hooked " + t.Name + "." + p.Name); }
                            catch { }
                        }
                    }
                }
            }
            catch { }
        }
    }

    public static class P
    {
        public static bool Skip() { return false; }
        public static void EmptyStr(ref string __result) { __result = ""; }
        public static void Guid(ref string __result) { __result = Boot.NOID ? "" : Boot.HWID; }
        public static void Mac(ref string __result) { __result = Boot.NOID ? "" : Boot.MAC; }
        public static void Key(ref string __result) { __result = Boot.KEY; }
        public static void DumpMsg()
        {
            try
            {
                var t = AccessTools.TypeByName("DarkMobile.ClientFingerprint");
                object Get(string n) => AccessTools.Property(t, n).GetValue(null, null);
                Boot.Log("SEND platform=" + Get("Platform") + " flags=" + Get("Flags") +
                    " key=" + Get("Key") + " detail='" + Get("Detail") + "'");
            }
            catch (Exception e) { Boot.Log("dump fail: " + e.Message); }
        }
        public static void NoIfs(ref System.Net.NetworkInformation.NetworkInterface[] __result)
        {
            __result = new System.Net.NetworkInformation.NetworkInterface[0];
        }
    }
}
