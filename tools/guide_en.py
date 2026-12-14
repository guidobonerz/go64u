"""English text of the go64u user guide. Built by tools/user_guide.py; keep it
in step with guide_de.py, the README and the commands' help texts. Part I
explains how to use the program, part II is the reference."""

from guide_lib import bullets, code, h1, h2, h3, image, note, p, part, table  # noqa: F401

part("Part I — Using go64u", "Starting, the monitor window, the virtual keyboard, "
     "picture effects, recording and casting")

# ---- 1 Introduction ----------------------------------------------------------

h1("Introduction")
p("""go64u controls one or more Ultimate 64 over the network. It shows the
picture and sound of the devices live in a monitor window, types on the C64
through a virtual keyboard, loads programs and disk images by drag and drop,
records the screen as MP4 and casts it to a streaming platform. Everything
the device can do is also available as commands on the command line and in
an interactive terminal mode.""")
p("""This guide describes how to use go64u: starting it, setting up devices,
working with the monitor window and its toolbar, choosing a picture effect,
recording and casting. Part II is the reference of the configuration file
and of every command.""")

h2("The three modes")
table(["Call", "Mode", "Purpose"], [
    ["`go64u`", "Monitor window", "The graphical interface: live picture and sound of "
     "all devices, toolbar, virtual keyboard, recording and casting."],
    ["`go64u --terminal`", "Terminal mode", "An interactive prompt (REPL) with every "
     "command and a few more that only make sense there."],
    ["`go64u <command>`", "Command line", "A single command, for scripts and quick "
     "actions."],
], [0.24, 0.2, 0.56])

h2("What you need")
bullets(
    "An **Ultimate 64** (or several) in the same network, with a known IP address.",
    "The configuration file **`.go64u.yaml`** with at least one device (chapter 2).",
    "For the monitor window, a graphics card with OpenGL 2.1 or newer.",
)
note("""FFmpeg does not have to be installed: everything recording and
casting need is part of the program.""")

# ---- 2 Quick start ----------------------------------------------------------

h1("Installation and quick start")
h2("The configuration file")
p("""go64u looks for `.go64u.yaml` in the program folder first. If it is
somewhere else, set the environment variable `GO64U_CONFIG_PATH` to its
folder. One device is enough to begin with:""")
code("""Devices:
  U64:
    Description: "My Ultimate 64"
    IsDefault: true
    IfOnlineAutostart: true
    IpAddress: 192.168.1.64
    VideoPort: 11000
    AudioPort: 11001
    DebugPort: 11002
ScreenshotFolder: C:/Users/me/Pictures/
RecordingFolder: C:/Users/me/Videos/""")
note("""Each Ultimate 64 needs its own ports: it sends its picture and
sound there. If you leave the ports out, or two devices have the same,
go64u assigns a free block at start. The folders end with a slash; the
file name is appended as it is.""", "Caution")
note("""You do not have to enter every device by hand: go64u searches the
local network for Ultimate devices at start and adds the ones it finds to
the file (see Finding devices in chapter 3).""", "Note")
h2("Starting")
code("""go64u                       # the monitor window
go64u --terminal            # the terminal mode
go64u -d U64 reset          # one command for the device U64""")
p("""In the monitor window every device shows a test card until it can be
reached. With `IfOnlineAutostart: true` picture and sound start by
themselves as soon as the device comes online; otherwise the play button
starts them.""")

# ---- 3 Monitor window ----------------------------------------------------------

h1("The monitor window")
image("gui_main.png", "The monitor window: toolbar, device cards, monitors, virtual "
      "keyboard and the hint line")
p("""The window has the **toolbar** at the top, the **device cards** on the
left, the **monitors** on the right, the **virtual keyboard** below them
and, at the bottom, the **hint line**, which says what the button under
the mouse does. The window sizes itself to its content.""")

h2("Device cards")
p("""Every device of the configuration has a card with its description and
a status light. A click on the card — or on the device's monitor — selects
it: toolbar, keyboard and sound always belong to the selected device.""")
table(["Light", "Meaning"], [
    ["green", "The device can be reached."],
    ["red", "The device does not answer."],
    ["grey", "Not checked yet."],
], [0.2, 0.8])
p("""The devices are checked every 5 seconds. The arrow above the cards
folds the sidebar to a narrow strip and unfolds it again. With only **one**
device there is no sidebar, and its monitor fills the window.""")

h3("Renaming a device")
p("""The name lights up while the mouse is over a card. A **double click**
on the card makes it editable, with the whole name selected, so that
typing replaces it.""")
table(["Input", "Effect"], [
    ["Arrow keys, Home, End", "Move the cursor; with Ctrl by word."],
    ["Shift with these keys", "Extends the selection."],
    ["Mouse", "A click places the cursor, dragging selects, Shift+click extends the "
     "selection, a double click selects a word."],
    ["Ctrl+A", "Selects everything."],
    ["Ctrl+C, Ctrl+X, Ctrl+V", "Copy, cut and paste through the system clipboard "
     "(macOS: Cmd)."],
    ["Backspace, Delete", "Delete the selection or one character; with Ctrl a word."],
    ["Enter, or a click elsewhere", "Saves the name."],
    ["Esc", "Cancels."],
], [0.34, 0.66])
p("""The name is saved as the device's `Description` in the configuration
file and also appears in its test card. The key of the device, which
`--device` uses, stays the same.""")

h2("Finding devices")
p("""go64u finds the Ultimate devices on the local network by itself. The
search runs in the background at every start of the monitor window, again
with the **Scan** button in the toolbar, and as the command `go64u scan`.""")
table(["Found device", "What happens"], [
    ["Not configured yet", "It is added to `Devices` in the configuration file, with "
     "its host name as key and name, its address, its id and ports of its own. Its "
     "card and monitor appear at once."],
    ["Known by its id, new address", "The `IpAddress` of its entry is updated — for "
     "instance after the router has given it another address."],
    ["Known by its address, no id yet", "Its id is added to the entry as `UniqueId`."],
], [0.34, 0.66])
bullets(
    "The search covers the 254 addresses around each private IPv4 address of the "
    "computer (a /24). Larger networks are not searched completely.",
    "Each device gets its own block of ten ports: `11000`, `21000` … `61000`, then "
    "`11010`, `21010` …; picture, sound and debug are block +0, +1 and +2.",
    "Before every change the configuration file is copied to `.go64u.yaml.bak`. The "
    "rest of the file, comments included, stays as it is.",
    "`DisableAutoScan: true` turns the search at start off; the button and the "
    "command still work.",
)
note("""A device is recognised by the id it reports itself. Older firmware
reports none; such devices are recognised by their address only and are
added a second time when the address changes. Devices with a network
password are only found if `Password` in the configuration matches.""", "Note")

h2("The toolbar")
p("""The buttons act on the selected device. While it cannot be reached
they are grey and do nothing; the hint line still explains them.""")
table(["Button", "Function"], [
    ["Play / Stop", "Starts or stops the device's picture and sound."],
    ["Pause", "Halts and resumes the machine (the DMA line stops the CPU; timers keep "
     "running). Green while paused."],
    ["Keyboard", "Shows and hides the virtual keyboard. Only available while at least "
     "one device can be reached."],
    ["Sound", "Turns listening to the sound on and off. Only the selected device is "
     "ever heard."],
    ["Picture", "Turns the live picture in the monitor on and off."],
    ["Screenshot", "Saves the shown picture as PNG in the `ScreenshotFolder`."],
    ["Record", "Starts and stops an MP4 recording in the `RecordingFolder`. Red while "
     "recording."],
    ["Cast", "Starts and stops casting to the streaming platform. Yellow while on air."],
    ["Source", "Chooses what is cast: the Ultimate picture, the whole screen or a "
     "single window."],
    ["Overlay", "Turns the overlay image for cast and recording on and off."],
    ["Cameras", "A list of the configured USB cameras to switch on and off."],
    ["CRT", "Steps through the monitor's picture effect: off, lite, CRT, TV (chapter 5)."],
    ["Expand", "Shows only the monitor of the selected device, at full size."],
    ["Scan", "Searches the local network for Ultimate devices and adds new ones (see "
     "Finding devices). Green while the search runs; works without a selected device "
     "being reachable."],
    ["Menu", "Opens and closes the menu of the Ultimate, like the menu button on the "
     "device."],
    ["Reset", "Resets the machine."],
    ["Power off", "Shuts the Ultimate 64 down; a running recording or cast is ended "
     "first."],
], [0.2, 0.8])

h2("Monitors")
bullets(
    "Every device has a panel in the grid (two columns); the selected one has a white frame.",
    "Without a live picture — device off, not reachable or picture turned off — the "
    "panel shows a **test card** with the device name.",
    "The picture has the resolution of the Ultimate 64, 384 × 272 pixels, and is "
    "enlarged without smoothing.",
    "The monitors always end above the hint line: if the window is too low they "
    "shrink, keeping their shape.",
    "`HiresMode: true` averages each pair of fields, which steadies interlaced pictures.",
)

h2("Sound display")
p("""The black field in the toolbar shows the sound of the selected device.
A click switches between two views:""")
bullets(
    "**Waveform** — the signal as on an oscilloscope.",
    "**Spectrum** — green bars per frequency band with yellow, slowly falling peak marks.",
)
p("""With two active SID sockets there are two fields (left and right),
otherwise one. `SoundAnalyzer` in the configuration sets the view at
start.""")

h2("Drag and drop")
p("""Files can be dragged from the file manager onto the window. A file
goes to the device whose monitor it is dropped on, otherwise to the
selected one.""")
table(["File", "What happens"], [
    ["Program (`prg`)", "Is loaded and started."],
    ["Disk image (`d64`, `g64`, `d71`, `g71`, `d81`)", "Is mounted on drive A, the "
     "machine is reset and the first program started with `LOAD\"*\",8,1` and `RUN`."],
    ["Disk image with the **Shift** key held", "Is only mounted on drive A: no reset, "
     "no loading."],
], [0.4, 0.6])
note("""Shift must be down at the moment the file is dropped. It is only
detected reliably on Windows, because the window has no keyboard focus
while something is dragged in from another program.""")

# ---- 4 Keyboard ----------------------------------------------------------

h1("The keyboard")
h2("The virtual keyboard")
p("""The virtual keyboard is that of the C64, in its character set. A click
on a key sends the character to the selected device. It can only be shown
while a device can be reached, and disappears when none is left.""")
table(["Keys", "Function"], [
    ["`F1` – `F8`", "The function keys."],
    ["Colour fields", "Set the text colour; with `FC` or `BC` the border or "
     "background colour."],
    ["Shift, Commodore key, `CTRL`", "Latch (green) and stay until clicked again. The "
     "keys then show the characters they produce in that state."],
    ["Reverse, upper/lower", "Switch reverse video and the character set."],
    ["`FC`, `BC`", "While latched, a colour field sets the border colour (`FC`) or "
     "the background colour (`BC`) directly in the VIC."],
    ["`RUN`, `LIST`", "Type the command and RETURN."],
    ["`DIR`", "Types `LOAD\"$\",8` and RETURN."],
    ["`LOAD`", "Types `LOAD\"*\",8,1` and RETURN."],
    ["`AUTO`", "Loads the first program of the disk and starts it."],
], [0.34, 0.66])

h2("The real keyboard")
p("""While the window has the focus, the keys of your keyboard go to the
selected device as well — the virtual keyboard does not have to be visible.
Letters, digits and punctuation follow your keyboard layout (German and
US).""")
table(["Key", "C64"], [
    ["Enter", "RETURN"],
    ["Arrow keys", "Cursor"],
    ["Backspace", "DEL"],
    ["Delete", "INST"],
    ["Home", "HOME"],
    ["Esc", "RUN/STOP"],
    ["F1 – F8", "F1 – F8"],
    ["Shift", "SHIFT"],
    ["Ctrl (macOS: Command)", "Commodore key"],
    ["Alt", "CTRL"],
], [0.4, 0.6])

# ---- 5 Picture effects ----------------------------------------------------------

h1("Monitor picture and CRT effects")
image("gui_tv.png", "On the right a test card with the TV effect: curved glass, shadow "
      "mask and darkening towards the corners")
p("""The CRT button steps the selected device through four pictures; the
hint line names the current one. Every device has its own setting.""")
table(["Step", "Picture"], [
    ["`off`", "Sharp pixels, no effect."],
    ["`lite`", "Light scanlines only. Bright pixels have wider lines than dark ones."],
    ["`crt`", "Strong scanlines and the glow of the phosphor around bright areas."],
    ["`tv`", "A television: scanlines, shadow mask, bloom, curved glass with round "
     "corners and darkening towards the edge."],
], [0.16, 0.84])
p("""`CrtMode` in the configuration sets the step each device starts with
(chapter 7).""")
note("""Scanlines need room: in small panels, below two screen pixels per
line, they are faded out because they would only show as moiré. In the
expanded monitor they are visible.""")
note("""Cast and recording only know the `crt` effect. It is on there in
every step but `off`; `lite` and `tv` only act in the monitor window.""",
     "Caution")

# ---- 6 Recording ----------------------------------------------------------

h1("Recording, casting and cameras")
h2("Screenshot and recording")
bullets(
    "**Screenshot** saves `screenshot_<date>_<time>.png` in the `ScreenshotFolder`. "
    "With the `crt` effect the shot includes the scanlines.",
    "**Record** writes `stream_<date>_<time>.mp4` to the `RecordingFolder`, with "
    "picture and sound. If picture or sound is turned off, only the other part is "
    "recorded.",
    "With `RecordSplit: true` in the configuration a recording of picture and sound "
    "writes two files instead, `…_video.mp4` and `…_audio.m4a`. Both share one "
    "timeline, so they fit again when laid at the same start in an editing program.",
)
h2("Casting")
p("""Cast sends to the target `twitch` of `StreamingTargets`. The source
button sets what is sent:""")
table(["Source", "Content"], [
    ["Ultimate", "The picture of the Ultimate 64, with overlay and cameras."],
    ["Screen", "The computer's whole screen."],
    ["a window", "A single window; the list shows all open ones."],
], [0.2, 0.8])
p("Changing the source while on air restarts the cast with the new source.")
h2("Overlay")
p("""The overlay is a 1920 × 1080 PNG with a transparent area in which the
Ultimate picture appears. `Overlay` in the configuration names the file
and the position and size of the picture in it. The overlay button turns
it on and off for cast and recording.""")
h2("USB cameras")
p("""Any number of webcams can be set up under `Cameras`. They are drawn
under the overlay, so the overlay needs a transparent window where each
one is. The cameras button switches each one on; a running camera shows a
preview under the device cards.""")
bullets(
    "`DeviceID` must match the device name exactly. On Windows, "
    "`ffmpeg -list_devices true -f dshow -i dummy` lists the cameras.",
    "`CaptureWidth`, `CaptureHeight`, `Framerate` and `InputFormat` are optional. If a "
    "camera delivers no picture, `InputFormat: mjpeg` with a resolution it offers "
    "often helps.",
)

part("Part II — Reference", "The configuration file and every command of the "
     "command line and the terminal mode")

# ---- 7 Configuration ----------------------------------------------------------

h1("The configuration file")
p("""`.go64u.yaml` is in the program folder or in the folder
`GO64U_CONFIG_PATH` names.""")
h2("Devices")
p("One entry per device under `Devices`; its key is the name for `--device`.")
table(["Field", "Values", "Meaning"], [
    ["`Description`", "text", "Name on the device card and in the test card."],
    ["`IsDefault`", "`true`, `false`", "The device selected at start."],
    ["`IfOnlineAutostart`", "`true`, `false`", "Picture and sound start by themselves "
     "as soon as the device comes online."],
    ["`CrtMode`", "`off`, `lite`, `crt`, `tv`", "Picture effect at start. Default `off`; "
     "`true` means `crt`."],
    ["`HiresMode`", "`true`, `false`", "Averages each pair of fields (interlace)."],
    ["`SoundAnalyzer`", "`wave`, `spectrum`", "Sound display at start. Default `wave`."],
    ["`IpAddress`", "address", "IP address of the Ultimate 64. The search updates it "
     "when a device known by its `UniqueId` has a new one."],
    ["`UniqueId`", "text", "The id the device reports. Entered by the search; lets it "
     "recognise the device under a new address."],
    ["`VideoPort`, `AudioPort`, `DebugPort`", "number", "The ports the device sends to; "
     "different for each device. Left out or used twice, they are replaced by a free "
     "block at start."],
], [0.3, 0.24, 0.46])
h2("General settings")
table(["Field", "Meaning"], [
    ["`ScreenshotFolder`, `RecordingFolder`, `DumpFolder`, `DownloadFolder`",
     "Folders for screenshots, recordings, memory dumps and downloads."],
    ["`StreamingTargets`", "Name and RTMP address per platform, e.g. "
     "`twitch: rtmp://live.twitch.tv/app/<key>`."],
    ["`VirtualKeyboardActive`", "`true` shows the virtual keyboard right at start."],
    ["`RecordSplit`", "`true`: the record button writes picture and sound to two "
     "files (chapter 6)."],
    ["`DisableAutoScan`", "`true`: no search for devices at the start of the monitor "
     "window (chapter 3)."],
    ["`Password`", "The network password of the Ultimate, if one is set there."],
    ["`LogLevel`", "Verbosity of the FFmpeg messages; `debug` also prints the "
     "monitor's measurements."],
    ["`ResourceUrl`, `DatabaseClient`", "The database for the `query` command."],
], [0.42, 0.58])
h2("Overlay and cameras")
code("""Overlay:
  ImagePath: C:/stream/overlay.png   # 1920x1080, picture area transparent
  X: 160
  Y: 100
  WIDTH: 1536
  HEIGHT: 1088
Cameras:
  webcam:                       # the name in the camera list
    DeviceID: "HD WebCam"       # exact device name (dshow / v4l2)
    X: 980                      # position in the 1280x720 output frame
    Y: 60
    WIDTH: 280
    HEIGHT: 210
    InputFormat: mjpeg          # optional, like CaptureWidth/-Height, Framerate""")

# ---- 8 Commands ----------------------------------------------------------

h1("Commands")
p("""Every command can be called as `go64u <command>` or typed in terminal
mode. It goes to the default device or to the one named with `--device`
(`-d`).""")
h2("Machine")
table(["Command", "Effect"], [
    ["`devices`", "Shows the configured devices."],
    ["`info`", "Shows information about the device."],
    ["`online`", "Checks whether the device answers."],
    ["`scan`", "Searches the local network for Ultimate devices and lists them as "
     "`[NEW]` (added, with its ports), `[MOVED]` (address updated) or `[KNOWN]` "
     "(chapter 3)."],
    ["`reset`", "Resets the machine; the settings stay."],
    ["`reboot`", "Reboots: sets the cartridge up again and resets."],
    ["`pause`, `resume`", "Halts and resumes the CPU."],
    ["`poweroff`", "Shuts the device down (usually without an answer)."],
    ["`togglemenu`", "Opens and closes the Ultimate's menu."],
    ["`message [text] [x] [y]`", "Writes a text at a screen position."],
    ["`readmem [address]`", "Reads memory. `--length`/`-l` length (default 1), "
     "`--output`/`-o` file name (default `output.bin`), `--type`/`-t` `file` or `bin`."],
    ["`writemem [address] [value]`", "Sets one byte (POKE): value 00–ff, address 0–ffff."],
], [0.34, 0.66])
h2("Programs, cartridges and drives")
table(["Command", "Effect"], [
    ["`run [file] [address]`", "Loads a program by DMA and starts it."],
    ["`load [file] [address]`", "Loads a program without starting it."],
    ["`crt [file]`", "Loads a cartridge and starts it."],
    ["`mount [drive] [file]`", "Mounts a disk image (d64/g64/d71/g71/d81)."],
    ["`unmount [drive]`", "Removes the disk image."],
    ["`drives`", "Shows the drives."],
    ["`ls [path/disk image]`", "Lists files of the Ultimate (USB stick, SD card, disk "
     "images). `--filter`/`-f` pattern like `*.prg`, `--memaddress`/`-m` shows the "
     "start address."],
], [0.34, 0.66])
h2("Picture and sound")
table(["Command", "Effect"], [
    ["`video start`, `video stop`", "Starts and stops the video stream."],
    ["`audio start`, `audio stop`", "Starts and stops the audio stream."],
    ["`debug start`, `debug stop`", "Starts and stops the debug stream; picture and "
     "sound are stopped for it."],
    ["`screenshot`", "Saves a screenshot. `--scale` size in percent (default 100)."],
    ["`screenmem`", "Shows D011, D016, D018 and the VIC's memory bank."],
], [0.34, 0.66])

# ---- 9 Terminal ----------------------------------------------------------

h1("The terminal mode")
p("""`go64u --terminal` opens a prompt that takes every command of chapter
8 and remembers the current device and directory. These commands exist
only there:""")
table(["Command", "Effect"], [
    ["`device [name]`", "Switches the device; without a name it shows the current one."],
    ["`cd [path/disk image]`", "Changes the directory on the Ultimate."],
    ["`asc`", "Sound control: choose a device, play and stop its sound."],
    ["`stream`", "Casts to a platform. `--target` name from `StreamingTargets`, "
     "`--record` also records (`audio`, `video`, `both`, or `split` for separate video and audio files), `--no-overlay` leaves the "
     "overlay out (`stream`, `record`, `both`)."],
    ["`query`", "Searches the database; without options for disk images of the "
     "current year."],
    ["`quit`", "Ends the program."],
], [0.3, 0.7])
h2("The database search")
p("`query` filters with these options and then opens a prompt of its own.")
table(["Option", "Filter"], [
    ["`--name`, `--group`, `--handle`", "Name, group, handle"],
    ["`--category`, `--subcat`, `--repo`", "Category, subcategory, repository"],
    ["`--year`, `--latest`", "Year (default: the current one), month"],
    ["`--rating`, `--type`", "Rating, file type"],
    ["`--offset`, `--limit`", "First result and count (default 80)"],
    ["`--ignoreDefaults`", "Without the default filters"],
    ["`--get`", "Downloads the files"],
], [0.42, 0.58])
table(["Command in the search", "Effect"], [
    ["`category`", "Shows the categories."],
    ["`filter`", "Shows and sets the filters."],
    ["`list`", "Lists the results."],
    ["`quit`", "Leaves the search."],
], [0.3, 0.7])

# ---- 10 Troubleshooting ----------------------------------------------------------

h1("When something does not work")
table(["What you see", "What to do"], [
    ["The status light stays red.", "Check the IP address; the device must be switched "
     "on and in the same network."],
    ["Test card instead of the live picture although the device is green.", "Press "
     "play and check that the picture (the eye) is on. With several devices the ports "
     "must differ; go64u corrects double ones at start and says so in the console."],
    ["A device is missing from the cards.", "Press Scan. It must be switched on and in "
     "the same network; with a network password, `Password` must match."],
    ["A device appears twice after its address changed.", "Its firmware reports no id, "
     "or the first entry has no `UniqueId` yet. Remove the entry with the old address "
     "from the configuration file."],
    ["No sound.", "Only the selected device is heard. Check that the sound button is "
     "on and which output device the computer is using."],
    ["The keyboard cannot be shown.", "It is only available while a device can be "
     "reached."],
    ["No scanlines in the `lite` or `tv` effect.", "The panel is too small; expand "
     "the monitor."],
    ["Cast does not start.", "`StreamingTargets` needs a target `twitch`; the machine "
     "must be running (play)."],
    ["The picture stutters slightly.", "The C64 delivers about 50 pictures per second. "
     "It is only smooth when the screen runs at 50 Hz."],
], [0.4, 0.6])
