using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.Diagnostics;
using System.Drawing;
using System.Globalization;
using System.IO;
using System.Linq;
using System.Net.NetworkInformation;
using System.Runtime.InteropServices;
using System.Text;
using System.Windows.Forms;

static class GameWindows
{
    public const string Root = @"C:\Games";
    public const string Launcher = "DarkStory NewBorn";

    [DllImport("user32.dll")]
    static extern bool SetForegroundWindow(IntPtr window);
    [DllImport("user32.dll")]
    static extern bool IsIconic(IntPtr window);
    [DllImport("user32.dll")]
    static extern bool ShowWindowAsync(IntPtr window, int command);

    public static Process[] Find()
    {
        return Process.GetProcessesByName("DarkstoryMobile")
            .Concat(Process.GetProcessesByName(Launcher)).ToArray();
    }

    public static string Slot(Process process)
    {
        string path = process.MainModule.FileName;
        foreach (string slot in new[] { "DS1", "DS2" })
            if (path.StartsWith(Path.Combine(Root, slot) + "\\", StringComparison.OrdinalIgnoreCase))
                return slot;
        return "--";
    }

    public static string Open(string slot)
    {
        var processes = Find();
        try
        {
            var occupied = new HashSet<string>();
            bool found = false;
            foreach (var p in processes.OrderByDescending(p => p.ProcessName == "DarkstoryMobile"))
            {
                string current = Slot(p);
                occupied.Add(current == "--" ? p.Id.ToString() : current);
                if (current != slot) continue;
                found = true;
                IntPtr window = p.MainWindowHandle;
                if (window == IntPtr.Zero) continue;
                if (IsIconic(window)) ShowWindowAsync(window, 9);
                return SetForegroundWindow(window) ? "Activated" : "Already open - select it on the taskbar";
            }
            if (found) return "Already running - waiting for a window";
            if (occupied.Count >= 2) return "Two game sessions already detected";
            string folder = Path.Combine(Root, slot);
            string exe = Path.Combine(folder, Launcher + ".exe");
            if (!File.Exists(exe)) return "Missing " + exe + " - run 1_setup_folders.bat";
            using (Process.Start(new ProcessStartInfo(exe) { WorkingDirectory = folder }))
                return "Launch requested";
        }
        finally { foreach (var p in processes) p.Dispose(); }
    }
}

static class WindowsProxy
{
    // WinINet's per-connection option union includes an 8-byte FILETIME.
    [StructLayout(LayoutKind.Sequential)]
    struct Option { public int Id; public long Value; }

    [StructLayout(LayoutKind.Sequential)]
    struct Options
    {
        public int Size;
        public IntPtr Connection;
        public int Count, Error;
        public IntPtr Items;
    }

    [DllImport("wininet.dll", CharSet = CharSet.Unicode)]
    static extern bool InternetQueryOption(IntPtr handle, int option, ref Options list, ref int size);

    [DllImport("kernel32.dll")]
    static extern IntPtr GlobalFree(IntPtr memory);

    static string Endpoint(string value)
    {
        var pair = value.Trim().Split(new[] { '=' }, 2);
        var address = pair.Last();
        if (!address.Contains("://")) address = "http://" + address;
        Uri uri;
        if (!Uri.TryCreate(address, UriKind.Absolute, out uri) || uri.Host.Length == 0)
            return "(hidden)";
        var prefix = pair.Length == 2 && new[] { "http", "https", "ftp", "socks" }
            .Contains(pair[0], StringComparer.OrdinalIgnoreCase) ? pair[0] + ": " : "";
        return prefix + uri.Host + (uri.Port > 0 ? ":" + uri.Port : "");
    }

    public static string Describe(int flags, string server)
    {
        string manual = "Off";
        if ((flags & 2) != 0)
            manual = string.IsNullOrWhiteSpace(server) ? "On" :
                string.Join("  /  ", server.Split(new[] { ';' }, StringSplitOptions.RemoveEmptyEntries).Select(Endpoint));
        return "Auto-detect: " + ((flags & 8) != 0 ? "On" : "Off") +
            "    |    Setup script: " + ((flags & 4) != 0 ? "On" : "Off") +
            Environment.NewLine + "Manual proxy: " + manual;
    }

    public static string Read()
    {
        const int perConnection = 75, flagsUi = 10, proxyServer = 2;
        int stride = Marshal.SizeOf(typeof(Option));
        int size = Marshal.SizeOf(typeof(Options));
        var list = new Options { Size = size, Count = 2, Items = Marshal.AllocHGlobal(2 * stride) };
        IntPtr second = IntPtr.Add(list.Items, stride);
        IntPtr server = IntPtr.Zero;
        try
        {
            Marshal.StructureToPtr(new Option { Id = flagsUi }, list.Items, false);
            Marshal.StructureToPtr(new Option { Id = proxyServer }, second, false);
            if (!InternetQueryOption(IntPtr.Zero, perConnection, ref list, ref size))
                return "Windows proxy settings unavailable";
            server = new IntPtr(Marshal.PtrToStructure<Option>(second).Value);
            return Describe((int)Marshal.PtrToStructure<Option>(list.Items).Value, Marshal.PtrToStringUni(server));
        }
        finally
        {
            if (server != IntPtr.Zero) GlobalFree(server);
            Marshal.FreeHGlobal(list.Items);
        }
    }
}

sealed class NetworkView : Form
{
    readonly Label summary = new Label { Dock = DockStyle.Fill, TextAlign = ContentAlignment.MiddleLeft };
    readonly ListView adapters = new ListView { Dock = DockStyle.Fill, View = View.Details,
        FullRowSelect = true, BorderStyle = BorderStyle.None, ShowItemToolTips = true };
    readonly TextBox proxy = new TextBox { Multiline = true, ReadOnly = true, Dock = DockStyle.Fill,
        BorderStyle = BorderStyle.None, ScrollBars = ScrollBars.Vertical };
    readonly Timer timer = new Timer { Interval = 5000 };

    public NetworkView(Form owner)
    {
        Text = "DarkStory  /  Local network";
        StartPosition = FormStartPosition.CenterParent;
        Font = owner.Font;
        BackColor = owner.BackColor;
        ForeColor = owner.ForeColor;
        MinimumSize = new Size(720, 460);
        ClientSize = new Size(900, 530);
        var layout = new TableLayoutPanel { Dock = DockStyle.Fill, ColumnCount = 1, RowCount = 5, Padding = new Padding(16) };
        layout.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
        foreach (int h in new[] { 48, 0, 34, 80, 56 })
            layout.RowStyles.Add(h == 0 ? new RowStyle(SizeType.Percent, 100) : new RowStyle(SizeType.Absolute, h));
        Controls.Add(layout);
        var mint = Color.FromArgb(83, 233, 184);
        summary.ForeColor = mint;
        adapters.BackColor = proxy.BackColor = Color.FromArgb(24, 37, 48);
        adapters.ForeColor = proxy.ForeColor = ForeColor;
        adapters.Columns.Add("Adapter", 190);
        adapters.Columns.Add("Link", 110);
        adapters.Columns.Add("Current MAC", 170);
        adapters.Columns.Add("Local IP addresses", 360);
        layout.Controls.Add(summary);
        layout.Controls.Add(adapters);
        layout.Controls.Add(new Label { Text = "WINDOWS PROXY   /   Current user, LAN (WinINet)",
            ForeColor = mint, Dock = DockStyle.Fill, TextAlign = ContentAlignment.MiddleLeft });
        layout.Controls.Add(proxy);
        var tools = new Panel { Dock = DockStyle.Fill };
        tools.Controls.Add(new Label { Text = "MAC belongs to the adapter, not a window.\r\nWindows proxy is shared. Games may ignore it.",
            Dock = DockStyle.Fill, TextAlign = ContentAlignment.MiddleLeft, ForeColor = Color.Silver });
        tools.Controls.Add(SettingsButton("Windows proxy", "ms-settings:network-proxy"));
        tools.Controls.Add(SettingsButton("Adapters", "ncpa.cpl"));
        layout.Controls.Add(tools);
        Activated += (s,e) => UpdateView();
        timer.Tick += (s,e) => UpdateView();
        Shown += (s,e) => { UpdateView(); timer.Start(); };
        FormClosed += (s,e) => timer.Dispose();
    }

    Button SettingsButton(string title, string target)
    {
        var button = new Button { Text = title, Dock = DockStyle.Right, Width = 140,
            FlatStyle = FlatStyle.Flat, ForeColor = summary.ForeColor, BackColor = proxy.BackColor };
        button.Click += (s,e) => {
            try
            {
                using (Process.Start(new ProcessStartInfo(target) {
                    UseShellExecute = true, WorkingDirectory = Environment.SystemDirectory })) { }
            }
            catch (Win32Exception ex) { MessageBox.Show(this, ex.Message, title); }
        };
        return button;
    }

    void UpdateView()
    {
        var items = new List<ListViewItem>();
        try
        {
            bool available = NetworkInterface.GetIsNetworkAvailable();
            foreach (var adapter in NetworkInterface.GetAllNetworkInterfaces()
                .Where(n => n.NetworkInterfaceType != NetworkInterfaceType.Loopback)
                .OrderByDescending(n => n.OperationalStatus == OperationalStatus.Up).ThenBy(n => n.Name))
            {
                string ips;
                try
                {
                    ips = string.Join(", ", adapter.GetIPProperties().UnicastAddresses.Select(a => a.Address.ToString()));
                }
                catch (NetworkInformationException) { ips = "Unavailable"; }
                var mac = BitConverter.ToString(adapter.GetPhysicalAddress().GetAddressBytes()).Replace('-', ':');
                var item = new ListViewItem(new[] { adapter.Name, adapter.OperationalStatus.ToString(),
                    mac.Length == 0 ? "--" : mac, ips.Length == 0 ? "--" : ips });
                item.ToolTipText = adapter.Description + Environment.NewLine + ips;
                items.Add(item);
            }
            summary.Text = "LOCAL NETWORK   /   " + (available ? "Connected" : "Disconnected") +
                "      " + DateTime.Now.ToString("HH:mm:ss") + "   /   5s refresh";
        }
        catch (NetworkInformationException)
        {
            items.Clear();
            summary.Text = "Local network information unavailable";
        }
        adapters.BeginUpdate();
        adapters.Items.Clear();
        adapters.Items.AddRange(items.ToArray());
        adapters.EndUpdate();
        string settings = WindowsProxy.Read();
        if (proxy.Text != settings) proxy.Text = settings;
    }
}
sealed class Sample
{
    public int Pid;
    public DateTime Start, At;
    public double Clock, ProcessorSeconds, Memory;
    public double? Cpu;
    public string State, Slot, Name;

    public void Compare(Sample previous, int cores)
    {
        if (previous == null || Start != previous.Start || Clock <= previous.Clock) return;
        double used = ProcessorSeconds - previous.ProcessorSeconds;
        if (used >= 0) Cpu = Math.Min(100, 100 * used / (Clock - previous.Clock) / cores);
    }

    public string Csv()
    {
        return string.Format(CultureInfo.InvariantCulture, "{0:o},{1},{2:o},{3:F2},{4:F2},{5}",
            At, Pid, Start, Cpu, Memory, State);
    }
}

sealed class HistoryPlot : Panel
{
    public struct Point
    {
        public double Time, Memory;
        public double? Cpu;
    }
    public readonly Queue<Point> Points = new Queue<Point>();
    public HistoryPlot() { DoubleBuffered = true; }

    protected override void OnPaint(PaintEventArgs e)
    {
        base.OnPaint(e);
        if (Points.Count == 0) return;
        Graphics g = e.Graphics;
        g.SmoothingMode = System.Drawing.Drawing2D.SmoothingMode.AntiAlias;
        double peak = Math.Max(1, Math.Ceiling(Points.Max(p => p.Memory) / 1024));
        double latest = Points.Last().Time;
        int top = Font.Height + 16, height = Height - top - 10;
        if (height <= 0) return;
        using (var cpu = new Pen(Color.FromArgb(83, 233, 184), 2))
        using (var ram = new Pen(Color.FromArgb(255, 186, 102), 2))
        using (var grid = new Pen(Color.FromArgb(47, 65, 76)))
        {
            g.DrawString("CPU   0-100%", Font, cpu.Brush, 10, 6);
            g.DrawString("RAM   0-" + peak + " GiB", Font, ram.Brush, Width / 3, 6);
            g.DrawString("5 MIN   /   GAME TOTAL", Font, Brushes.Silver, Width * 2 / 3, 6);
            for (int i = 0; i <= 4; i++)
                g.DrawLine(grid, 10, top + height*i/4, Width-10, top + height*i/4);
            Point? last = null;
            Func<double,float> x = t => (float)(Width-10 - (latest-t)*(Width-20)/300);
            Func<double,float> y = v => (float)(top + height*(1-v));
            foreach (Point p in Points)
            {
                if (last.HasValue && p.Time - last.Value.Time < 6)
                {
                    Point a = last.Value;
                    g.DrawLine(ram, x(a.Time), y(a.Memory/(1024*peak)), x(p.Time), y(p.Memory/(1024*peak)));
                    if (a.Cpu.HasValue && p.Cpu.HasValue)
                        g.DrawLine(cpu, x(a.Time), y(a.Cpu.Value/100), x(p.Time), y(p.Cpu.Value/100));
                }
                last = p;
            }
        }
    }
}

sealed class GameMonitor : Form
{
    readonly Stopwatch clock = Stopwatch.StartNew();
    readonly Timer timer = new Timer { Interval = 2000 };
    readonly Dictionary<int,Sample> active = new Dictionary<int,Sample>();
    readonly Queue<Sample> history = new Queue<Sample>();
    readonly Label totals = new Label { Dock = DockStyle.Fill, TextAlign = ContentAlignment.MiddleLeft };
    readonly Label status = new Label { Dock = DockStyle.Fill, TextAlign = ContentAlignment.MiddleLeft };
    readonly ListView rows = new ListView { Dock = DockStyle.Fill, View = View.Details,
        BorderStyle = BorderStyle.None, FullRowSelect = true };
    readonly HistoryPlot plot = new HistoryPlot { Dock = DockStyle.Fill };
    readonly ListBox events = new ListBox { Dock = DockStyle.Fill, IntegralHeight = false, BorderStyle = BorderStyle.None };
    readonly Color mint = Color.FromArgb(83, 233, 184);
    readonly Color panel = Color.FromArgb(24, 37, 48);

    [STAThread]
    static void Main()
    {
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);
        Application.Run(new GameMonitor());
    }

    GameMonitor()
    {
        Text = "DarkStory  /  Performance Monitor";
        Font = new Font("Segoe UI", 10);
        BackColor = Color.FromArgb(12, 22, 32);
        ForeColor = Color.WhiteSmoke;
        MinimumSize = new Size(800, 640);
        ClientSize = new Size(970, 760);
        StartPosition = FormStartPosition.CenterScreen;
        var layout = new TableLayoutPanel { Dock = DockStyle.Fill, ColumnCount = 1, RowCount = 8, Padding = new Padding(18) };
        layout.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
        foreach (int h in new[] { 48, 46, 52, 170, 0, 25, 86, 36 })
            layout.RowStyles.Add(h == 0 ? new RowStyle(SizeType.Percent, 100) : new RowStyle(SizeType.Absolute, h));
        Controls.Add(layout);
        var bar = new Panel { Dock = DockStyle.Fill };
        bar.Controls.Add(new Label { Text = "DARKSTORY   /   MONITOR", Dock = DockStyle.Fill,
            Font = new Font(Font.FontFamily, 14, FontStyle.Bold), TextAlign = ContentAlignment.MiddleLeft });
        bar.Controls.Add(ActionButton("Network", (s,e) => {
            using (var network = new NetworkView(this)) network.ShowDialog(this);
        }));
        bar.Controls.Add(ActionButton("Refresh", (s,e) => Scan()));
        bar.Controls.Add(ActionButton("Export CSV", Export));
        var sessions = new Panel { Dock = DockStyle.Fill };
        sessions.Controls.Add(new Label { Dock = DockStyle.Fill, TextAlign = ContentAlignment.MiddleLeft,
            Text = @"C:\Games   /   Open or focus    |    Shared Windows network", ForeColor = Color.Silver });
        foreach (string id in new[] { "DS2", "DS1" })
        {
            string slot = id;
            sessions.Controls.Add(ActionButton(slot, (s,e) => {
                try { Log(slot + "    " + GameWindows.Open(slot)); }
                catch (Exception ex)
                {
                    if (!(ex is Win32Exception || ex is InvalidOperationException || ex is NotSupportedException)) throw;
                    Log(slot + "    Cannot check or open game: " + ex.Message);
                }
            }));
        }
        var logTitle = new Label { Text = "PROCESS EVENTS   /   LOCAL TIME", Dock = DockStyle.Fill, ForeColor = mint };
        foreach (Control c in new Control[] { bar, sessions, totals, plot, rows, logTitle, events, status })
            layout.Controls.Add(c);
        foreach (Control c in new Control[] { rows, events, plot })
        {
            c.BackColor = panel;
            c.ForeColor = ForeColor;
        }
        totals.Font = new Font(Font.FontFamily, 14, FontStyle.Bold);
        totals.ForeColor = mint;
        status.ForeColor = Color.Silver;
        foreach (string name in new[] { "Slot", "Process", "PID", "CPU", "RAM (MiB)", "Uptime", "Status", "Login" })
            rows.Columns.Add(name);
        rows.Resize += (s,e) => {
            int[] weights = { 7, 22, 9, 9, 13, 13, 15, 12 };
            for (int i = 0; i < weights.Length; i++)
                rows.Columns[i].Width = Math.Max(50, (rows.ClientSize.Width-24)*weights[i]/100);
        };
        timer.Tick += (s,e) => Scan();
        Shown += (s,e) => { Scan(); timer.Start(); };
        FormClosed += (s,e) => timer.Dispose();
    }

    Button ActionButton(string text, EventHandler click)
    {
        var button = new Button { Text = text, Dock = DockStyle.Right, Width = 125,
            FlatStyle = FlatStyle.Flat, BackColor = panel, ForeColor = mint };
        button.Click += click;
        return button;
    }

    void Log(string message)
    {
        events.Items.Insert(0, DateTime.Now.ToString("HH:mm:ss") + "    " + message);
        if (events.Items.Count > 200) events.Items.RemoveAt(200);
    }

    void EndSample(Sample old)
    {
        history.Enqueue(new Sample { Pid = old.Pid, Start = old.Start, At = DateTime.UtcNow,
            Clock = clock.Elapsed.TotalSeconds, State = "Ended" });
        Log("PID " + old.Pid + "    Ended");
        active.Remove(old.Pid);
    }

    void Scan()
    {
        Process[] processes;
        try { processes = GameWindows.Find(); }
        catch (Exception ex)
        {
            if (!(ex is Win32Exception || ex is InvalidOperationException)) throw;
            status.Text = "Refresh failed. Showing last readings: " + ex.Message;
            return;
        }
        var seen = new HashSet<int>();
        var readings = new List<Sample>();
        foreach (Process process in processes)
        using (process)
        {
            int pid = process.Id;
            seen.Add(pid);
            try
            {
                var current = new Sample { Pid = pid, Start = process.StartTime.ToUniversalTime(),
                    Memory = process.WorkingSet64 / 1048576.0, ProcessorSeconds = process.TotalProcessorTime.TotalSeconds,
                    Clock = clock.Elapsed.TotalSeconds, At = DateTime.UtcNow,
                    State = process.MainWindowHandle == IntPtr.Zero ? "No window" : "Running" };
                Sample old;
                active.TryGetValue(pid, out old);
                if (old != null && old.Start != current.Start) { EndSample(old); old = null; }
                current.Name = process.ProcessName;
                current.Slot = old == null ? "--" : old.Slot;
                if (old == null)
                {
                    try { current.Slot = GameWindows.Slot(process); }
                    catch (Win32Exception) { /* Path may require elevated access. */ }
                    Log(current.Slot + "    PID " + pid + "    Detected");
                }
                current.Compare(old, Environment.ProcessorCount);
                active[pid] = current;
                history.Enqueue(current);
                readings.Add(current);
            }
            catch (Exception ex)
            {
                if (!(ex is InvalidOperationException || ex is Win32Exception || ex is NotSupportedException)) throw;
                // A process can exit or become inaccessible during sampling.
            }
        }
        foreach (int pid in active.Keys.Where(id => !seen.Contains(id)).ToArray()) EndSample(active[pid]);
        double now = clock.Elapsed.TotalSeconds;
        while (history.Count > 0 && history.Peek().Clock < now - 1800) history.Dequeue();
        var culture = CultureInfo.CurrentCulture;
        int scroll = rows.TopItem == null ? 0 : rows.TopItem.Index;
        rows.BeginUpdate();
        rows.Items.Clear();
        foreach (Sample s in readings.OrderBy(s => s.Pid))
        {
            TimeSpan age = s.At - s.Start;
            rows.Items.Add(new ListViewItem(new[] { s.Slot, s.Name, s.Pid.ToString(),
                s.Cpu.HasValue ? s.Cpu.Value.ToString("F1", culture) + "%" : "--",
                s.Memory.ToString("N1", culture), (int)age.TotalHours + age.ToString(@"\:mm\:ss"), s.State, "Unknown" }));
        }
        rows.EndUpdate();
        if (scroll > 0 && rows.Items.Count > scroll) rows.TopItem = rows.Items[scroll];
        double ram = readings.Sum(s => s.Memory);
        double? cpu = readings.All(s => s.Cpu.HasValue) ? readings.Sum(s => s.Cpu) : null;
        totals.Text = string.Format("PROCESSES   {0}      CPU   {1}      RAM   {2:N1} MiB",
            readings.Count, cpu.HasValue ? cpu.Value.ToString("F1") + "%" : "--", ram);
        plot.Points.Enqueue(new HistoryPlot.Point { Time = now, Memory = ram, Cpu = cpu });
        while (plot.Points.Peek().Time < now-300) plot.Points.Dequeue();
        plot.Invalidate();
        status.Text = DateTime.Now.ToString("HH:mm:ss") + "    /    " +
            (seen.Count > readings.Count ? "Unreadable: " + (seen.Count - readings.Count) + " (partial totals)" :
            seen.Count == 0 ? "Waiting for DarkStory" : "Process status only, not login status") +
            "    /    2s refresh    /    CSV: last 30 min";
    }

    void Export(object sender, EventArgs args)
    {
        using (var dialog = new SaveFileDialog { Filter = "CSV (*.csv)|*.csv",
            FileName = "Performance-" + DateTime.Now.ToString("yyyyMMdd-HHmmss") + ".csv" })
        {
            if (dialog.ShowDialog(this) != DialogResult.OK) return;
            try
            {
                using (var file = new StreamWriter(dialog.FileName, false, new UTF8Encoding(true)))
                {
                    file.WriteLine("ObservedUTC,PID,StartedUTC,CPUPercent,WorkingSetMiB,ProcessStatus");
                    foreach (Sample s in history) file.WriteLine(s.Csv());
                }
                Log("CSV saved: " + Path.GetFileName(dialog.FileName));
            }
            catch (Exception ex)
            {
                if (!(ex is IOException || ex is UnauthorizedAccessException)) throw;
                MessageBox.Show(this, ex.Message, "CSV export failed");
            }
        }
    }
}
