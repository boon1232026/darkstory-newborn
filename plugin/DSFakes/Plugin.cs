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
        // DS_SOCKS=host:port = redirect every outbound TCP connect of this
        // process through a local SOCKS5 relay (per-window public IP).
        internal static readonly string SOCKS = Env("DS_SOCKS", "");
        internal static System.Net.IPEndPoint RelayEP;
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
            PatchSockets();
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

        // Route every TCP Socket.Connect through the DS_SOCKS relay: the
        // relay gets the real destination from a SOCKS5 handshake the hook
        // performs right after the connect (or before the first send for
        // async paths). Non-TCP and loopback targets are left alone.
        static void PatchSockets()
        {
            if (SOCKS == "") return;
            try
            {
                var i = SOCKS.LastIndexOf(':');
                var ip = System.Net.IPAddress.Parse(SOCKS.Substring(0, i));
                RelayEP = new System.Net.IPEndPoint(ip, int.Parse(SOCKS.Substring(i + 1)));
            }
            catch (Exception e) { Log("socks off: bad DS_SOCKS " + e.Message); return; }
            int n = 0;
            foreach (var m in typeof(System.Net.Sockets.Socket).GetMethods(
                BindingFlags.Public | BindingFlags.Instance | BindingFlags.Static))
            {
                try
                {
                    if (m.Name == "Connect" || m.Name == "BeginConnect" || m.Name == "ConnectAsync")
                        H.Patch(m, prefix: new HarmonyMethod(typeof(SocksP), nameof(SocksP.Route)));
                    else if (m.Name == "EndConnect")
                        H.Patch(m, postfix: new HarmonyMethod(typeof(SocksP), nameof(SocksP.Handshook)));
                    else if (m.Name.StartsWith("Send") || m.Name.StartsWith("Receive"))
                        H.Patch(m, prefix: new HarmonyMethod(typeof(SocksP), nameof(SocksP.Pend)));
                    else
                        continue;
                    n++;
                }
                catch { }
            }
            var oc = AccessTools.Method(typeof(System.Net.Sockets.SocketAsyncEventArgs), "OnCompleted");
            if (oc != null)
            {
                try { H.Patch(oc, prefix: new HarmonyMethod(typeof(SocksP), nameof(SocksP.DoneArgs))); n++; }
                catch { }
            }
            Log("socks relay -> " + SOCKS + " (" + n + " methods hooked)");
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

    // SocksP rewrites every outbound TCP connect so it lands on the local
    // DS_SOCKS relay, then runs a SOCKS5 handshake for the real target —
    // after a sync connect, after EndConnect, after a SocketAsyncEventArgs
    // connect completes, or lazily before the first send/receive.
    public static class SocksP
    {
        static readonly System.Runtime.CompilerServices.ConditionalWeakTable<
            System.Net.Sockets.Socket, System.Net.EndPoint> pendingSock =
            new System.Runtime.CompilerServices.ConditionalWeakTable<
                System.Net.Sockets.Socket, System.Net.EndPoint>();
        static readonly System.Runtime.CompilerServices.ConditionalWeakTable<
            System.Net.Sockets.SocketAsyncEventArgs, System.Net.EndPoint> pendingArgs =
            new System.Runtime.CompilerServices.ConditionalWeakTable<
                System.Net.Sockets.SocketAsyncEventArgs, System.Net.EndPoint>();
        static readonly object sync = new object();

        static bool Skippable(System.Net.EndPoint t)
        {
            var ip = t as System.Net.IPEndPoint;
            return t.Equals(Boot.RelayEP) ||
                (ip != null && System.Net.IPAddress.IsLoopback(ip.Address));
        }

        // Connect*/BeginConnect*/ConnectAsync prefix: record the real
        // target and point the connect at the relay instead.
        public static void Route(object[] __args, System.Net.Sockets.Socket __instance)
        {
            try
            {
                if (__args == null || __args.Length == 0) return;
                if (__instance != null && __instance.ProtocolType != System.Net.Sockets.ProtocolType.Tcp) return;
                var e = __args[__args.Length - 1] as System.Net.Sockets.SocketAsyncEventArgs;
                if (e != null)
                {
                    var t = e.RemoteEndPoint;
                    if (t == null || Skippable(t)) return;
                    pendingArgs.Remove(e);
                    pendingArgs.Add(e, t);
                    e.RemoteEndPoint = Boot.RelayEP;
                    Boot.Log("route async -> " + t);
                    return;
                }
                System.Net.EndPoint tgt = null;
                if (__args[0] is System.Net.EndPoint)
                    tgt = (System.Net.EndPoint)__args[0];
                else if (__args.Length > 1 && __args[1] is int)
                {
                    if (__args[0] is string)
                        tgt = new System.Net.DnsEndPoint((string)__args[0], (int)__args[1]);
                    else if (__args[0] is System.Net.IPAddress)
                        tgt = new System.Net.IPEndPoint((System.Net.IPAddress)__args[0], (int)__args[1]);
                    else if (__args[0] is System.Net.IPAddress[])
                        tgt = new System.Net.IPEndPoint(((System.Net.IPAddress[])__args[0])[0], (int)__args[1]);
                }
                if (__instance == null || tgt == null || Skippable(tgt)) return;
                pendingSock.Remove(__instance);
                pendingSock.Add(__instance, tgt);
                if (__args[0] is System.Net.EndPoint)
                    __args[0] = Boot.RelayEP;
                else if (__args[0] is string)
                {
                    __args[0] = "127.0.0.1";
                    __args[1] = Boot.RelayEP.Port;
                }
                else if (__args[0] is System.Net.IPAddress)
                {
                    __args[0] = Boot.RelayEP.Address;
                    __args[1] = Boot.RelayEP.Port;
                }
                else if (__args[0] is System.Net.IPAddress[])
                {
                    __args[0] = new[] { Boot.RelayEP.Address };
                    __args[1] = Boot.RelayEP.Port;
                }
                Boot.Log("route -> " + tgt);
            }
            catch (Exception ex) { Boot.Log("route fail: " + ex.Message); }
        }

        // EndConnect postfix: async connect finished -> handshake now.
        public static void Handshook(System.Net.Sockets.Socket __instance)
        {
            Kick(__instance);
        }

        // Send*/Receive* prefix: lazy handshake before the first bytes.
        public static void Pend(System.Net.Sockets.Socket __instance)
        {
            Kick(__instance);
        }

        static void Kick(System.Net.Sockets.Socket s)
        {
            if (s == null) return;
            System.Net.EndPoint t;
            lock (sync)
            {
                if (!pendingSock.TryGetValue(s, out t)) return;
                pendingSock.Remove(s);
            }
            Handshake(s, t);
        }

        // SocketAsyncEventArgs.OnCompleted prefix — runs before the game's
        // Completed handlers so the handshake stays first on the wire.
        public static void DoneArgs(System.Net.Sockets.SocketAsyncEventArgs __instance)
        {
            try
            {
                if (__instance.LastOperation != System.Net.Sockets.SocketAsyncOperation.Connect) return;
                System.Net.EndPoint t;
                lock (sync)
                {
                    if (!pendingArgs.TryGetValue(__instance, out t)) return;
                    pendingArgs.Remove(__instance);
                }
                if (__instance.SocketError == System.Net.Sockets.SocketError.Success &&
                    __instance.ConnectSocket != null)
                    Handshake(__instance.ConnectSocket, t);
            }
            catch { }
        }

        static void Handshake(System.Net.Sockets.Socket s, System.Net.EndPoint t)
        {
            try
            {
                s.Send(new byte[] { 5, 1, 0 });
                var sel = Recv(s, 2);
                if (sel[0] != 5 || sel[1] != 0)
                    throw new System.Net.Sockets.SocketException();
                var req = new System.Collections.Generic.List<byte> { 5, 1, 0 };
                var ip = t as System.Net.IPEndPoint;
                if (ip != null && ip.Address.AddressFamily == System.Net.Sockets.AddressFamily.InterNetwork)
                {
                    req.Add(1);
                    req.AddRange(ip.Address.GetAddressBytes());
                    req.AddRange(BE16(ip.Port));
                }
                else if (ip != null)
                {
                    req.Add(4);
                    req.AddRange(ip.Address.GetAddressBytes());
                    req.AddRange(BE16(ip.Port));
                }
                else
                {
                    var d = (System.Net.DnsEndPoint)t;
                    var hb = System.Text.Encoding.ASCII.GetBytes(d.Host);
                    req.Add(3);
                    req.Add((byte)hb.Length);
                    req.AddRange(hb);
                    req.AddRange(BE16(d.Port));
                }
                s.Send(req.ToArray());
                var head = Recv(s, 4);
                if (head[1] != 0)
                    throw new System.Net.Sockets.SocketException(
                        (int)System.Net.Sockets.SocketError.ConnectionRefused);
                int alen = head[3] == 1 ? 4 : head[3] == 4 ? 16 : Recv(s, 1)[0];
                Recv(s, alen + 2);
                Boot.Log("socks up " + t);
            }
            catch (Exception ex)
            {
                Boot.Log("socks fail " + t + ": " + ex.Message);
                throw;
            }
        }

        static byte[] BE16(int p)
        {
            return new[] { (byte)(p >> 8), (byte)p };
        }

        static byte[] Recv(System.Net.Sockets.Socket s, int n)
        {
            var b = new byte[n];
            int off = 0;
            while (off < n)
            {
                var r = s.Receive(b, off, n - off, System.Net.Sockets.SocketFlags.None);
                if (r <= 0) throw new System.Net.Sockets.SocketException();
                off += r;
            }
            return b;
        }
    }
}
