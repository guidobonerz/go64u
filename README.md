# go64u

Ultimate64 Remote CLI

**go64u** is a tool for remote interaction with the Ultimate64 computer.

```
go64u [command] [flags]
```

The user guide — how to use the monitor window plus the reference of the configuration file and every command — is `doc/go64u-user-guide-en.pdf` (English) and `doc/go64u-user-guide-de.pdf` (German). Regenerate them with `python tools/user_guide.py` (needs `reportlab`; the text is in `tools/guide_en.py` and `tools/guide_de.py`).

## Contents

- [How to start](#how-to-start)
- [GUI Frontend](#gui-frontend)
- [Screenshots](#screenshots)
- [Installation](#installation)
- [Global Flags](#global-flags)
- Commands: [Machine](#machine-commands) · [Runner](#runner-commands) · [File](#file-commands) · [Drive](#drive-commands) · [Stream](#stream-commands) · [VIC](#vic-commands) · [Platform](#platform-commands)
- [Terminal Mode (REPL)](#terminal-mode-repl)
- [Todo](#todo)

---

## How to start

### Option 1 - UI Mode

```
go64u
```

### Option 2 - Terminal Mode (REPL)

```
go64u --terminal
```

### Option 3 - CLI Mode

```
go64u <command>
```

---

## GUI Frontend

The graphical interface is launched without the `--terminal` flag and uses **drazui_go** (`github.com/guidobonerz/drazui_go`), a small immediate-mode UI rendered with OpenGL in a GLFW window. The window sizes itself to its content and has a dark, square theme.

### Layout

The layout consists of three areas:

1. **Toolbar** (top) – Control buttons for the selected device
2. **Main area** – Device cards (left) + Video monitor grid (right)
3. **Footer** (bottom) – Status line with hover hints

### Toolbar Functions

| Button | Function |
|--------|----------|
| Play/Stop | Start/Stop all streams for the selected device |
| Pause | Pause the U64 (DMA line low) |
| Keyboard | Show/Hide the virtual keyboard |
| Audio | Enable/Disable audio monitoring with playback |
| Video | Enable/Disable video monitoring |
| Snapshot | Save a screenshot as PNG to the configured folder |
| Record | Start/Stop MP4 recording (video + audio; two separate files with `RecordSplit: true`) |
| Cast | Start/Stop streaming to a platform (e.g. Twitch) |
| Overlay | Enable/Disable the stream overlay |
| CRT | Cycle the monitor's CRT effect: off / lite (light scanlines) / CRT (scanlines + phosphor glow) / TV (shadow mask, bloom, curved glass, vignette). Cast and recording use the CRT effect in every mode but off |
| Expand | Expand the selected monitor to full size (toggle) |
| Scan | Scan the local network for Ultimate devices and add new ones to the device list (see [Device Discovery](#device-discovery-autoscan)). Not tied to the selected device |
| Menu | Open/Close the Ultimate menu of the U64 (same as its menu button or `togglemenu`) |
| Reset | Send a reset to the U64 |
| Power Off | Shut down the U64 |

### Device Cards

Each configured device is displayed as a card. The card shows:

- The device's description (its display name)
- Online status indicator (green = online, red = offline, gray = unchecked)

Clicking a card selects the device. The name lights up while the mouse is over the card; a **double click** makes it editable:

- The whole name is selected, so typing replaces it
- Cursor: arrow keys, Home/End, by word with Ctrl+arrow; a click places it
- Selection: Shift+arrows/Home/End, dragging with the mouse, Shift+click, double click on a word, Ctrl+A
- Clipboard: Ctrl+C, Ctrl+X, Ctrl+V (Cmd on macOS)
- **Enter** or a click elsewhere saves, **Esc** cancels

The new name is written to the device's `Description` in the config file (the previous file is kept as `.go64u.yaml.bak`); the device's key, used for `--device`, does not change.

The online check runs automatically every 5 seconds in the background. When a device transitions to online and has `IfOnlineAutostart` set, its streams start automatically.

When only **one device** is configured, the device-card column is hidden and that device's monitor is shown expanded by default.

### Device Discovery (Autoscan)

go64u can find the Ultimate devices on the local network itself. The scan runs

- in the GUI at every start, in the background (turn it off with `DisableAutoScan: true`),
- in the GUI from the **Scan** button in the toolbar,
- on the command line with `go64u scan`.

It asks every host of the local network for the Ultimate's REST API (`/v1/version`, then `/v1/info` for name, product and unique id). Scanned is the /24 around each private IPv4 address of the computer; larger networks are not searched completely. If a network `Password` is configured it is sent along; devices that expect another password are not found.

What happens with a device that was found:

| Case | Result |
|------|--------|
| Its unique id is configured, but with another IP address (e.g. a new DHCP lease) | The `IpAddress` of the existing entry is updated |
| Its IP address is configured, without a unique id | The id is added to the entry as `UniqueId` |
| Neither is configured | It is added to `Devices`: the key is its host name (or `U64_<ip>`), with `Description`, `IpAddress`, `UniqueId` and its own stream ports. In the GUI its card and monitor appear at once |

Devices on firmware without `/v1/info` report no unique id and are matched by IP address only.

**Stream ports.** Every device gets its own block of ten UDP ports so that two devices never try to bind the same port: `11000`, `21000`, ... `61000`, then `11010`, `21010`, ...; video, audio and debug are block +0, +1 and +2. Ports you have set yourself are kept. Devices in the config file without ports, or with ports another device already uses, also get a free block at start; that correction is not written to the file.

**Config file.** Changes are made in place: a new device is appended to the `Devices` section, a changed address or id replaces only its own line, comments and layout stay. The file as it was before the last change is kept next to it as `.go64u.yaml.bak`.

### Video Monitor

- Displays active video feeds in a grid layout
- Supports multiple simultaneous device streams
- Devices that are offline or have stopped streams show a test card with the device name
- Native resolution: 384x272 pixels (Ultimate64)
- Scaling with rounded corners
- Optional CRT scanline effect with phosphor bloom (per-device, default from `CrtMode`: `off`, `lite`, `crt` or `tv`)
- The grid always ends above the footer line: if the window is too low for full-width panels they shrink, keeping their aspect ratio
- Optional Hires (interlace) mode: merges each even/odd field pair by per-pixel color averaging (per-device `HiresMode` flag)

### Audio Analyzer

A per-device audio analyzer is shown below each monitor. **Click it to toggle** between the two views:

- **Waveform** (default) – real-time oscilloscope-style trace
- **Spectrum** – green frequency bars with falling yellow peak-hold markers, log-spaced frequency bands and a logarithmic (dB) amplitude scale

The number of panes follows the device's enabled SID sockets (queried from the device's *SID Sockets Configuration*): two panes (stereo L/R) for a dual-SID board, one pane (mono) otherwise. Each pane is capped at 150 px wide. The initial view is set per device via the `SoundAnalyzer` flag (`wave` or `spectrum`).

### Drag & Drop (Windows)

On Windows, files can be dragged and dropped onto a device monitor. The file is routed to the device whose monitor pane it was dropped on (or the selected device if dropped outside any pane):

- **PRG** files are loaded and run.
- **Disk images** (`d64`/`g64`/`d71`/`g71`/`d81`) are mounted on drive A, the machine is reset, and the first program is auto-loaded (`LOAD"*",8,1` + `RUN`).
- Hold **Shift** while dropping a disk image to only mount it on drive A: no reset, no auto-load.

### Recording & Streaming

- **Recording**: Saves `stream_<date>_<time>.mp4` to the configured `RecordingFolder`. If video or audio monitoring is off, only the other part is recorded
- **Separate files**: With `RecordSplit: true` a recording of video and audio writes two files that share one timeline, `stream_<date>_<time>_video.mp4` (H.264) and `stream_<date>_<time>_audio.m4a` (AAC), ready for editing. On the command line this is `stream --record split`
- **Casting**: Streams live to configured platforms (e.g. Twitch) via the `StreamingTargets` configuration
- Both use the `StreamRenderer` for video encoding, audio mixing, and optional overlay + USB camera compositing

### USB Cameras (Overlay)

One or more USB webcams can be configured under the `Cameras` map. Each entry is
captured via FFmpeg (`dshow` on Windows / `v4l2` on Linux), scaled to the
configured size, and composited into the stream at the given position. Cameras
are drawn **under** the overlay PNG, so the overlay should have a transparent
window at each camera rectangle to frame it.

- Activate cameras at runtime from the **camera dropdown** in the toolbar
  (a checkbox per configured camera). A live preview of each active camera is
  shown at the bottom of the device sidebar, under the device cards.
- Only **active** cameras are composited, and only while the overlay is rendered
  (the full-size output path).
- `DeviceID` must match the device name exactly. On Windows list cameras with:
  `ffmpeg -list_devices true -f dshow -i dummy`
- `CaptureWidth`, `CaptureHeight`, `Framerate` and `InputFormat` are optional.
  Leave them unset to let the device pick its default; set them to a combination
  the camera actually supports if the default fails to deliver frames. Some
  cameras expose no raw pin and need `InputFormat: mjpeg` together with a listed
  resolution (e.g. `1280x720@30`).

### Audio System

- Framework: `ebitengine/oto/v3`
- 48 kHz sample rate, stereo, 16-bit signed LE
- Real-time playback and monitoring

---

## Screenshots

### Stream Player - Monitor
#### Single Stream
![Stream Player Monitor](https://github.com/guidobonerz/go64u/blob/main/doc/gui_streamplayer.png)
#### Multiple Stream
![Stream Player Monitor](https://github.com/guidobonerz/go64u/blob/main/doc/four_monitors.png)
#### Virtual keyboard
![Stream Player Monitor](https://github.com/guidobonerz/go64u/blob/main/doc/expanded_monitor.png)

### Folder structure with icons
![Styled Directory](https://github.com/guidobonerz/go64u/blob/main/doc/list.png)

### Audio Stream Player - Terminal
![Audio Stream Player](https://github.com/guidobonerz/go64u/blob/main/doc/streamplayer.png)

---

## Installation

The app tries to find the config file first in the app folder. If this is the wrong location,
create an environment variable **GO64U_CONFIG_PATH** where the **.go64u.yaml** file is located.

The structure of the file is currently as follows:

```yaml
LogLevel: ffmpeg_loglevel
Devices:
  DEVICE_NAME1:
    Description: "Device Nme"
    IsDefault: true
    IfOnlineAutostart: true
    CrtMode: tv              # initial CRT effect: off (default), lite, crt or tv (true = crt)
    HiresMode: false         # merge interlaced field pairs (per-pixel average)
    SoundAnalyzer: spectrum  # initial audio analyzer: "wave" (default) or "spectrum"
    IpAddress: <ip of device>
    UniqueId: "2C9B96"       # optional: the id the device reports; the network scan fills it in
    VideoPort: 11000         # optional: without ports the device gets a free port block
    AudioPort: 11001
    DebugPort: 11002
  DEVICE_NAME2:
    Description: "Device name"
    IfOnlineAutostart: false
    IpAddress: <ip of device>
    VideoPort: 21000
    AudioPort: 21001
    DebugPort: 21002
StreamingTargets:
  twitch: rtmp://live.twitch.tv/app/<stream_key>
  OTHER: rtmp://
ResourceUrl: http://hackerswithstyle.se/leet/search
DatabaseClient: Assembly64  
DumpFolder: <path to dump folder>
ScreenshotFolder: <path to screenshot folder>
RecordingFolder: <path to recording folder>
RecordSplit: false # true: GUI recordings write video and audio to separate files
DisableAutoScan: false # true: the GUI does not scan the network for Ultimate devices at startup
Overlay:
  ImagePath: <path to 1920x1080 overlay PNG with transparent stream area>
  X: 160
  Y: 100
  WIDTH: 1536
  HEIGHT: 1088
Cameras:
  webcam:                       # map key = label shown in the camera dropdown
    DeviceID: "HD WebCam"       # exact dshow (Windows) / v4l2 (Linux) device name
    X: 980                      # position in the 1280x720 output frame
    Y: 60
    WIDTH: 280
    HEIGHT: 210
    # Optional native capture parameters (leave unset for the device default):
    CaptureWidth: 1280
    CaptureHeight: 720
    Framerate: 30
    InputFormat: mjpeg          # dshow vcodec, e.g. "mjpeg" for cameras without a raw pin
  moderator:                    # add as many cameras as you like
    DeviceID: "Insta360 Link"
    X: 980
    Y: 290
    WIDTH: 280
    HEIGHT: 210
    InputFormat: mjpeg
```

> **Note:** Every Ultimate64 board needs its own ports. Devices added by the network scan get a free port block; ports that are missing or used twice in the file are replaced by a free block at start (see [Device Discovery](#device-discovery-autoscan)).

> **Note:** `Devices` does not have to list every board: boards found on the local network are added automatically.

> **Note:** Since version 0.6+, a separate installation of ffmpeg is no longer needed

---

## Global Flags

| Flag | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `--terminal` | – | bool | `false` | Run the application in terminal (REPL) mode |
| `--device` | `-d` | string | *(from config)* | Set device. Needed in non-terminal mode |

---

## Machine Commands

### `devices`
Show device configurations.

### `message [message] [x] [y]`
Writes a message on screen at a given position.

### `pause`
Pauses the U64 by pulling the DMA line low at a safe moment. This stops the CPU. Note that this does not stop any timers.

### `poweroff`
Shuts down the U64. Note that it is likely that you won't receive a valid response.

### `readmem [address]`
Reads several bytes from memory by a given length.

| Flag | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `--length` | `-l` | uint16 | `1` | Length of data to read |
| `--output` | `-o` | string | `output.bin` | Output file name |
| `--type` | `-t` | string | `file` | Output type: `file` or `bin` |

### `reboot`
Reboots the U64. Re-initializes the cartridge configuration and sends a reset to the machine.

### `reset`
Resets the U64. The current configuration is not changed.

### `resume`
Resumes the U64 after pause. The DMA line is released and the CPU will continue where it left off.

### `togglemenu`
Toggles the on-screen menu. Does the same thing as pressing the Menu button on an 1541 Ultimate cartridge or briefly pressing the Multi Button on the Ultimate 64.

### `writemem [address] [value]`
Sets one byte in memory (POKE). Writes a byte value (00-ff) to a memory address (0-ffff).

---

## Runner Commands

### `crt [file]`
Loads a cartridge file into the U64 and automatically starts it. The machine resets with the attached cartridge active. It does not alter the configuration of the Ultimate.

### `load [file] [address]`
Loads a program into the U64. The machine resets and loads the attached program into memory using DMA. It does not automatically run the program.

### `mount [drive] [file]`
Mounts a disk image (d64/g64/d71/g71/d81) on a given drive.

### `run [file] [address]`
Loads a program into the U64 and automatically starts it. The machine resets, loads the attached program into memory using DMA, then automatically runs the program.

### `unmount [drive]`
Unmounts a disk image from a given drive.

---

## File Commands

### `ls [path/diskimage]`
List files of the internal drive (USB Stick, SD Card, Disk Images, etc.).

| Flag | Short | Type | Default | Description |
|------|-------|------|---------|-------------|
| `--memaddress` | `-m` | bool | `false` | Display the start address of a program if possible |
| `--filter` | `-f` | string | *(empty)* | Filter the list by a match pattern like `*.prg` |

---

## Drive Commands

### `drives`
Show drive info.

---

## Stream Commands

### `audio [command]`
Starts/Stops the audio stream.

| Command | Description |
|---------|-------------|
| `audio start` | Start the audio stream |
| `audio stop` | Stop the audio stream |

### `debug [command]`
Starts/Stops the debug stream. Audio and video streams will be stopped.

| Command | Description |
|---------|-------------|
| `debug start` | Start the debug stream (audio/video streams will be stopped) |
| `debug stop` | Stop the debug stream |

### `video [command]`
Starts/Stops the video stream.

| Command | Description |
|---------|-------------|
| `video start` | Start the video stream |
| `video stop` | Stop the video stream |

---

## VIC Commands

### `screenmem`
Shows the current VIC states of D011/D016/D018 and the memory bank setup.

### `screenshot`
Takes a screenshot of the current screen.

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--scale` | int | `100` | Scale factor in percent (%) |

---

## Platform Commands

### `info`
Show device info.

### `online`
Check if the selected device is online (responds to HTTP requests).

### `scan`
Scan the local network for Ultimate devices and bring the device list and the config file up to date. See [Device Discovery (Autoscan)](#device-discovery-autoscan) for what is scanned and how devices are matched. Each device found is listed as:

| Status | Meaning |
|--------|---------|
| `[NEW]` | Not configured yet: added to the `Devices` section with its own stream port block |
| `[MOVED]` | Known by its `UniqueId` but found under another IP address: the `IpAddress` of its entry was updated |
| `[KNOWN]` | Already configured |

---

## Terminal Mode (REPL)

Terminal mode is started with `go64u --terminal`. It provides an interactive REPL where all standard commands are available plus the following **terminal-only commands**:

### `asc`
Interactive audio stream controller. Lets you select from configured devices, play/stop audio streams, and switch between devices interactively.

### `cd [path/diskimage]`
Change the folder on the internal drive. Only available in terminal mode because it maintains a persistent working directory across commands.

### `device [device_key]`
Switch the active device within the terminal session. Shows the current device if no key is provided.

### `query`
Query packages matching a filter. By default the filter is set to the current year and type=d64.

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--name` | string | *(empty)* | Filter by name |
| `--group` | string | *(empty)* | Filter by group |
| `--handle` | string | *(empty)* | Filter by handle |
| `--category` | string | *(empty)* | Filter by category |
| `--repo` | string | *(empty)* | Filter by repository |
| `--subcat` | string | *(empty)* | Filter by subcategory |
| `--year` | string | *(current year)* | Filter by year |
| `--rating` | string | *(empty)* | Filter by rating |
| `--type` | string | *(empty)* | Filter by type |
| `--latest` | string | *(current month)* | Filter by latest |
| `--offset` | int | `0` | Result offset |
| `--limit` | int | `80` | Result limit |
| `--ignoreDefaults` | bool | `false` | Ignore default filters |
| `--get` | bool | `false` | Download the files |

### `quit`
Quit the terminal and exit the application.

### `stream`
Stream to your favourite streaming platform (e.g. Twitch/YouTube). Starts both video and audio streams and pipes them through an RTMP encoder.

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--target` | string | *(empty)* | Streaming platform (e.g. twitch, youtube) |
| `--record` | string | *(empty)* | Record locally: `audio`, `video`, `both`, or `split` (writes `<name>_video.mp4` and `<name>_audio.m4a`) |
| `--no-overlay` | string | *(empty)* | Disable overlay for: `stream`, `record`, or `both` |

---

### Database Sub-REPL

After entering `query` (or its dedicated database mode), the following sub-commands are available within the database REPL:

#### `category`
Show categories.

#### `filter`
Show/set active filters.

#### `list`
List filtered results.

#### `quit`
Leave the database sub-REPL.

---

## Todo

- List and change dir (local and remote)
- Disassembler with dialect option
