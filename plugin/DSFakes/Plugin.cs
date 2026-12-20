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
            PatchWMI();
            AppDomain.CurrentDomain.AssemblyLoad += OnAssemblyLoaded;
            Log("ready hwid=" + HWID + " mac=" + MAC + " key=" + KEY);
        }

        // UnityEngine.SystemInfo.deviceUniqueIdentifier -> our fake hwid
        static void PatchSystemInfo()
        {
            try
            {
                var t = AccessTools.TypeByName("UnityEngine.SystemInfo");
                var m = t == null ? null : AccessTools.PropertyGetter(t, "deviceUniqueIdentifier");
                if (m != null)
                {
                    H.Patch(m, postfix: new HarmonyMethod(typeof(P), nameof(P.Guid)));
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

        // WMI queries return nothing, like Wine.
        static void PatchWMI()
        {
            try
            {
                var t = AccessTools.TypeByName("System.Management.ManagementObjectSearcher");
                var m = t == null ? null : AccessTools.Method(t, "Get");
                if (m != null)
                {
                    H.Patch(m, postfix: new HarmonyMethod(typeof(P), nameof(P.EmptyWMI)));
                    Log("hooked ManagementObjectSearcher.Get");
                }
            }
            catch (Exception e) { Log("WMI patch fail: " + e.Message); }
        }

        // Patch string members on game types that feed the client
        // fingerprint once Assembly-CSharp finishes loading.
        static void OnAssemblyLoaded(object sender, AssemblyLoadEventArgs e)
        {
            try
            {
                var name = e.LoadedAssembly.GetName().Name;
                if (!name.Contains("Assembly-CSharp"))
                    return;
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
        public static void Guid(ref string __result) { __result = Boot.HWID; }
        public static void Mac(ref string __result) { __result = Boot.MAC; }
        public static void Key(ref string __result) { __result = Boot.KEY; }
        public static void NoIfs(ref System.Net.NetworkInformation.NetworkInterface[] __result)
        {
            __result = new System.Net.NetworkInformation.NetworkInterface[0];
        }
        static System.Management.ManagementObjectCollection emptyWMI;
        public static void EmptyWMI(ref System.Management.ManagementObjectCollection __result)
        {
            __result = emptyWMI ?? (emptyWMI =
                new System.Management.ManagementObjectSearcher(
                    "SELECT Name FROM Win32_ComputerSystem WHERE 1 = 0").Get());
        }
    }
}
