"""Deutscher Text des go64u-Benutzerhandbuchs. Gebaut von tools/user_guide.py;
in Schritt halten mit guide_en.py, der README und den Hilfetexten der Befehle.
Teil I erklärt die Bedienung, Teil II ist die Referenz."""

from guide_lib import bullets, code, h1, h2, h3, image, note, p, part, table  # noqa: F401

part("Teil I — go64u benutzen", "Start, das Monitorfenster, die virtuelle Tastatur, "
     "Bildeffekte, Aufnahme und Streaming")

# ---- 1 Einführung ----------------------------------------------------------

h1("Einführung")
p("""go64u steuert einen oder mehrere Ultimate 64 über das Netzwerk fern. Es
zeigt Bild und Ton der Geräte live in einem Monitorfenster, tippt über eine
virtuelle Tastatur auf dem C64, lädt Programme und Disk-Images per Drag &
Drop, nimmt den Bildschirm als MP4 auf und überträgt ihn an eine
Streaming-Plattform. Alle Funktionen des Geräts stehen außerdem als Befehle
auf der Kommandozeile und in einem interaktiven Terminal-Modus bereit.""")
p("""Dieses Handbuch beschreibt, wie go64u benutzt wird: starten, Geräte
einrichten, das Monitorfenster und seine Werkzeugleiste bedienen, ein
Monitorbild wählen, aufnehmen und streamen. Teil II ist die Referenz der
Konfigurationsdatei und aller Befehle.""")

h2("Die drei Betriebsarten")
table(["Aufruf", "Betriebsart", "Zweck"], [
    ["`go64u`", "Monitorfenster", "Die grafische Oberfläche: Live-Bild und -Ton aller "
     "Geräte, Werkzeugleiste, virtuelle Tastatur, Aufnahme und Streaming."],
    ["`go64u --terminal`", "Terminal-Modus", "Eine interaktive Eingabezeile (REPL) mit "
     "allen Befehlen und einigen zusätzlichen, die nur dort sinnvoll sind."],
    ["`go64u <befehl>`", "Kommandozeile", "Ein einzelner Befehl, für Skripte und "
     "schnelle Handgriffe."],
], [0.24, 0.2, 0.56])

h2("Was Sie brauchen")
bullets(
    "Einen **Ultimate 64** (oder mehrere) im selben Netzwerk, dessen IP-Adresse Sie kennen.",
    "Die Konfigurationsdatei **`.go64u.yaml`** mit mindestens einem Gerät (Kapitel 2).",
    "Für das Monitorfenster eine Grafikkarte mit OpenGL 2.1 oder neuer.",
)
note("""FFmpeg muss nicht eigens installiert werden: alles, was Aufnahme und
Streaming brauchen, ist im Programm enthalten.""", "Hinweis")

# ---- 2 Schnellstart ----------------------------------------------------------

h1("Installation und Schnellstart")
h2("Die Konfigurationsdatei")
p("""go64u sucht die Datei `.go64u.yaml` zuerst im Programmordner. Liegt sie
woanders, setzen Sie die Umgebungsvariable `GO64U_CONFIG_PATH` auf ihren
Ordner. Für den Anfang genügt ein Gerät:""")
code("""Devices:
  U64:
    Description: "Mein Ultimate 64"
    IsDefault: true
    IfOnlineAutostart: true
    IpAddress: 192.168.1.64
    VideoPort: 11000
    AudioPort: 11001
    DebugPort: 11002
ScreenshotFolder: C:/Users/ich/Pictures/
RecordingFolder: C:/Users/ich/Videos/""")
note("""Jeder Ultimate 64 braucht eigene Ports: dorthin sendet er Bild und
Ton. Fehlen die Ports oder haben zwei Geräte dieselben, vergibt go64u beim
Start einen freien Block. Die Ordner enden mit einem Schrägstrich; der
Dateiname wird direkt angehängt.""", "Achtung")
note("""Sie müssen nicht jedes Gerät von Hand eintragen: go64u sucht beim
Start im lokalen Netz nach Ultimate-Geräten und trägt gefundene in die
Datei ein (siehe Geräte finden in Kapitel 3).""", "Hinweis")
h2("Starten")
code("""go64u                       # das Monitorfenster
go64u --terminal            # der Terminal-Modus
go64u -d U64 reset          # ein Befehl an das Gerät U64""")
p("""Im Monitorfenster erscheint jedes Gerät mit einem Testbild, bis es
erreichbar ist. Mit `IfOnlineAutostart: true` beginnen Bild und Ton von
selbst, sobald das Gerät online geht; sonst startet der Play-Knopf sie.""")

# ---- 3 Monitorfenster ----------------------------------------------------------

h1("Das Monitorfenster")
image("gui_main.png", "Das Monitorfenster: Werkzeugleiste, Gerätekarten, Monitore, "
      "virtuelle Tastatur und die Hinweiszeile")
p("""Das Fenster besteht aus der **Werkzeugleiste** oben, den **Gerätekarten**
links, den **Monitoren** rechts, darunter der **virtuellen Tastatur** und
ganz unten der **Hinweiszeile**, die erklärt, was der Knopf unter dem
Mauszeiger tut. Das Fenster passt seine Größe dem Inhalt an.""")

h2("Gerätekarten")
p("""Jedes Gerät der Konfiguration hat eine Karte mit seiner Beschreibung
und einer Statusanzeige. Ein Klick auf die Karte — oder auf den Monitor
des Geräts — wählt es aus: Werkzeugleiste, Tastatur und Ton gehören immer
dem ausgewählten Gerät.""")
table(["Anzeige", "Bedeutung"], [
    ["grün", "Das Gerät ist erreichbar."],
    ["rot", "Das Gerät antwortet nicht."],
    ["grau", "Noch nicht geprüft."],
], [0.2, 0.8])
p("""Die Erreichbarkeit wird alle 5 Sekunden geprüft. Der Pfeil über den
Karten klappt die Seitenleiste zu einem schmalen Streifen ein und wieder
aus. Ist nur **ein** Gerät eingerichtet, entfällt die Seitenleiste, und
sein Monitor füllt das Fenster.""")

h3("Ein Gerät umbenennen")
p("""Der Name wird heller hinterlegt, solange die Maus über einer Karte
steht. Ein **Doppelklick** auf die Karte macht ihn editierbar; der ganze
Name ist dabei markiert, sodass Tippen ihn ersetzt.""")
table(["Eingabe", "Wirkung"], [
    ["Pfeiltasten, Pos1, Ende", "Bewegen den Cursor; mit Strg wortweise."],
    ["Umschalt mit diesen Tasten", "Erweitert die Auswahl."],
    ["Maus", "Ein Klick setzt den Cursor, Ziehen markiert, Umschalt+Klick erweitert "
     "die Auswahl, ein Doppelklick markiert ein Wort."],
    ["Strg+A", "Markiert alles."],
    ["Strg+C, Strg+X, Strg+V", "Kopieren, Ausschneiden und Einfügen über die "
     "Zwischenablage des Systems (macOS: Befehl)."],
    ["Rücktaste, Entf", "Löschen die Auswahl oder ein Zeichen; mit Strg ein Wort."],
    ["Eingabe oder ein Klick woandershin", "Speichert den Namen."],
    ["Esc", "Bricht ab."],
], [0.34, 0.66])
p("""Der Name wird als `Description` des Geräts in der Konfigurationsdatei
gespeichert und erscheint auch in seinem Testbild. Der Schlüssel des
Geräts, den `--device` benutzt, bleibt gleich.""")

h2("Geräte finden")
p("""go64u findet die Ultimate-Geräte im lokalen Netz selbst. Die Suche
läuft bei jedem Start des Monitorfensters im Hintergrund, erneut mit dem
Knopf **Suchen** in der Werkzeugleiste und als Befehl `go64u scan`.""")
table(["Gefundenes Gerät", "Was geschieht"], [
    ["Noch nicht eingerichtet", "Es wird unter `Devices` in die Konfigurationsdatei "
     "eingetragen, mit seinem Hostnamen als Schlüssel und Name, seiner Adresse, "
     "seiner Kennung und eigenen Ports. Karte und Monitor erscheinen sofort."],
    ["An der Kennung bekannt, neue Adresse", "Die `IpAddress` seines Eintrags wird "
     "aktualisiert — etwa nachdem der Router ihm eine andere Adresse gegeben hat."],
    ["An der Adresse bekannt, noch ohne Kennung", "Seine Kennung wird als `UniqueId` "
     "im Eintrag ergänzt."],
], [0.34, 0.66])
bullets(
    "Durchsucht werden die 254 Adressen um jede private IPv4-Adresse des Rechners "
    "(ein /24). Größere Netze werden nicht vollständig durchsucht.",
    "Jedes Gerät bekommt einen eigenen Block von zehn Ports: `11000`, `21000` … "
    "`61000`, danach `11010`, `21010` …; Bild, Ton und Debug sind Block +0, +1 und +2.",
    "Vor jeder Änderung wird die Konfigurationsdatei nach `.go64u.yaml.bak` kopiert. "
    "Der Rest der Datei bleibt samt Kommentaren, wie er ist.",
    "`DisableAutoScan: true` schaltet die Suche beim Start ab; Knopf und Befehl "
    "funktionieren weiter.",
)
note("""Ein Gerät wird an der Kennung erkannt, die es selbst meldet. Ältere
Firmware meldet keine; solche Geräte werden nur an der Adresse erkannt und
bei geänderter Adresse ein zweites Mal eingetragen. Geräte mit
Netzwerk-Passwort werden nur gefunden, wenn `Password` in der Konfiguration
passt.""", "Hinweis")

h2("Die Werkzeugleiste")
p("""Die Knöpfe wirken auf das ausgewählte Gerät. Solange es nicht
erreichbar ist, sind sie grau und reagieren nicht; die Hinweiszeile erklärt
sie trotzdem.""")
table(["Knopf", "Funktion"], [
    ["Play / Stop", "Startet oder beendet Bild und Ton des Geräts."],
    ["Pause", "Hält die Maschine an und setzt sie fort (die DMA-Leitung stoppt die CPU; "
     "Timer laufen weiter). Grün, solange pausiert."],
    ["Tastatur", "Blendet die virtuelle Tastatur ein und aus. Nur wählbar, wenn "
     "mindestens ein Gerät erreichbar ist."],
    ["Ton", "Schaltet das Mithören des Tons ein und aus. Zu hören ist immer nur das "
     "ausgewählte Gerät."],
    ["Bild", "Schaltet das Live-Bild im Monitor ein und aus."],
    ["Bildschirmfoto", "Speichert das gezeigte Bild als PNG im `ScreenshotFolder`."],
    ["Aufnahme", "Startet und beendet eine MP4-Aufnahme im `RecordingFolder`. Rot, "
     "solange aufgenommen wird."],
    ["Cast", "Startet und beendet die Übertragung an die Streaming-Plattform. Gelb, "
     "solange gesendet wird."],
    ["Quelle", "Wählt, was übertragen wird: das Ultimate-Bild, der ganze Bildschirm "
     "oder ein einzelnes Fenster."],
    ["Overlay", "Schaltet das Overlay-Bild für Übertragung und Aufnahme ein und aus."],
    ["Kameras", "Eine Liste der eingerichteten USB-Kameras zum An- und Abwählen."],
    ["CRT", "Schaltet den Bildeffekt des Monitors weiter: aus, lite, CRT, TV (Kapitel 5)."],
    ["Vergrößern", "Zeigt nur den Monitor des ausgewählten Geräts, in voller Größe."],
    ["Suchen", "Sucht im lokalen Netz nach Ultimate-Geräten und trägt neue ein (siehe "
     "Geräte finden). Grün, solange die Suche läuft; funktioniert auch, wenn das "
     "ausgewählte Gerät nicht erreichbar ist."],
    ["Menü", "Öffnet und schließt das Menü des Ultimate, wie der Menü-Taster am "
     "Gerät."],
    ["Reset", "Setzt die Maschine zurück."],
    ["Ausschalten", "Schaltet den Ultimate 64 aus; laufende Aufnahmen und "
     "Übertragungen werden vorher beendet."],
], [0.2, 0.8])

h2("Monitore")
bullets(
    "Jedes Gerät hat ein Feld im Raster (zwei Spalten); das ausgewählte ist weiß umrandet.",
    "Ohne Live-Bild — Gerät aus, nicht erreichbar oder Bild abgeschaltet — zeigt das "
    "Feld ein **Testbild** mit dem Gerätenamen.",
    "Das Bild hat die Auflösung des Ultimate 64, 384 × 272 Punkte, und wird ohne "
    "Weichzeichnen vergrößert.",
    "Die Monitore enden immer über der Hinweiszeile: ist das Fenster zu niedrig, "
    "werden sie kleiner und behalten ihre Form.",
    "`HiresMode: true` mittelt je zwei Halbbilder; das beruhigt Interlace-Bilder.",
)

h2("Tonanzeige")
p("""Das schwarze Feld in der Werkzeugleiste zeigt den Ton des ausgewählten
Geräts. Ein Klick wechselt zwischen zwei Ansichten:""")
bullets(
    "**Wellenform** — der Verlauf des Signals wie auf einem Oszilloskop.",
    "**Spektrum** — grüne Balken je Frequenzband mit gelben, langsam fallenden "
    "Spitzenmarken.",
)
p("""Sind am Gerät zwei SID-Sockel aktiv, erscheinen zwei Felder (links und
rechts), sonst eines. `SoundAnalyzer` in der Konfiguration legt die Ansicht
beim Start fest.""")

h2("Drag & Drop")
p("""Dateien lassen sich aus dem Dateimanager auf das Fenster ziehen. Die
Datei geht an das Gerät, auf dessen Monitor sie fallen gelassen wird, sonst
an das ausgewählte.""")
table(["Datei", "Was geschieht"], [
    ["Programm (`prg`)", "Wird geladen und gestartet."],
    ["Disk-Image (`d64`, `g64`, `d71`, `g71`, `d81`)", "Wird in Laufwerk A eingelegt, "
     "die Maschine zurückgesetzt und das erste Programm mit `LOAD\"*\",8,1` und `RUN` "
     "gestartet."],
    ["Disk-Image mit gedrückter **Umschalttaste**", "Wird nur in Laufwerk A eingelegt: "
     "kein Reset, kein Laden."],
], [0.4, 0.6])
note("""Die Umschalttaste muss im Moment des Loslassens gedrückt sein. Sie
wird nur unter Windows zuverlässig erkannt, weil das Fenster beim Ziehen
aus einem anderen Programm keinen Tastaturfokus hat.""", "Hinweis")

# ---- 4 Tastatur ----------------------------------------------------------

h1("Die Tastatur")
h2("Die virtuelle Tastatur")
p("""Die virtuelle Tastatur bildet die des C64 nach, in dessen Zeichensatz.
Ein Klick auf eine Taste schickt das Zeichen an das ausgewählte Gerät. Sie
lässt sich nur einblenden, solange ein Gerät erreichbar ist, und
verschwindet, wenn keines mehr erreichbar ist.""")
table(["Tasten", "Funktion"], [
    ["`F1` – `F8`", "Die Funktionstasten."],
    ["Farbfelder", "Setzen die Schriftfarbe; mit `FC` oder `BC` die Rahmen- oder "
     "Hintergrundfarbe."],
    ["Umschalt-, Commodore-Taste, `CTRL`", "Rasten ein (grün) und bleiben, bis sie "
     "wieder angeklickt werden. Die Tasten zeigen dann die Zeichen, die sie in "
     "dieser Lage erzeugen."],
    ["Invers, Groß/Klein", "Schalten die inverse Darstellung und den Zeichensatz um."],
    ["`FC`, `BC`", "Solange eingerastet, setzt ein Farbfeld die Rahmenfarbe (`FC`) "
     "oder die Hintergrundfarbe (`BC`) direkt im VIC."],
    ["`RUN`, `LIST`", "Tippen den Befehl samt RETURN."],
    ["`DIR`", "Tippt `LOAD\"$\",8` und RETURN."],
    ["`LOAD`", "Tippt `LOAD\"*\",8,1` und RETURN."],
    ["`AUTO`", "Lädt das erste Programm der Diskette und startet es."],
], [0.34, 0.66])

h2("Die echte Tastatur")
p("""Solange das Fenster den Fokus hat, gehen auch die Tasten Ihrer
Tastatur an das ausgewählte Gerät — die virtuelle Tastatur muss dazu nicht
sichtbar sein. Buchstaben, Ziffern und Satzzeichen folgen Ihrer
Tastaturbelegung (deutsch und US).""")
table(["Taste", "C64"], [
    ["Eingabe", "RETURN"],
    ["Pfeiltasten", "Cursor"],
    ["Rücktaste", "DEL"],
    ["Entf", "INST"],
    ["Pos1", "HOME"],
    ["Esc", "RUN/STOP"],
    ["F1 – F8", "F1 – F8"],
    ["Umschalt", "SHIFT"],
    ["Strg (macOS: Befehl)", "Commodore-Taste"],
    ["Alt", "CTRL"],
], [0.4, 0.6])

# ---- 5 Bildeffekte ----------------------------------------------------------

h1("Monitorbild und CRT-Effekte")
image("gui_tv.png", "Rechts ein Testbild mit dem Effekt TV: gewölbtes Glas, Lochmaske "
      "und Abdunklung zu den Ecken")
p("""Der Knopf CRT schaltet für das ausgewählte Gerät durch vier Bilder; die
Hinweiszeile nennt das aktuelle. Jedes Gerät hat seine eigene Einstellung.""")
table(["Stufe", "Bild"], [
    ["`off`", "Scharfe Bildpunkte, kein Effekt."],
    ["`lite`", "Nur leichte Rasterzeilen. Helle Punkte haben breitere Zeilen als dunkle."],
    ["`crt`", "Kräftige Rasterzeilen und das Glühen des Phosphors um helle Flächen."],
    ["`tv`", "Ein Fernseher: Rasterzeilen, Lochmaske, Überstrahlen, gewölbtes Glas mit "
     "runden Ecken und Abdunklung zum Rand."],
], [0.16, 0.84])
p("""`CrtMode` in der Konfiguration legt für jedes Gerät fest, mit welcher
Stufe es startet (Kapitel 7).""")
note("""Rasterzeilen brauchen Platz: in kleinen Feldern, unter zwei
Bildschirmpunkten je Zeile, werden sie ausgeblendet, weil sie sonst nur als
Moiré erscheinen. Im vergrößerten Monitor sind sie zu sehen.""", "Hinweis")
note("""Übertragung und Aufnahme kennen nur den Effekt `crt`. Er ist dort
in jeder Stufe außer `off` aktiv; `lite` und `tv` wirken nur im
Monitorfenster.""", "Achtung")

# ---- 6 Aufnahme ----------------------------------------------------------

h1("Aufnahme, Streaming und Kameras")
h2("Bildschirmfoto und Aufnahme")
bullets(
    "**Bildschirmfoto** speichert `screenshot_<Datum>_<Zeit>.png` im `ScreenshotFolder`. "
    "Mit dem Effekt `crt` enthält das Foto die Rasterzeilen.",
    "**Aufnahme** schreibt `stream_<Datum>_<Zeit>.mp4` in den `RecordingFolder`, mit "
    "Bild und Ton. Ist das Bild oder der Ton abgeschaltet, wird nur der andere Teil "
    "aufgenommen.",
    "Mit `RecordSplit: true` in der Konfiguration schreibt eine Aufnahme von Bild und "
    "Ton stattdessen zwei Dateien, `…_video.mp4` und `…_audio.m4a`. Beide teilen sich "
    "eine Zeitachse und passen im Schnittprogramm wieder zusammen, wenn sie am selben "
    "Startpunkt liegen.",
)
h2("Streaming")
p("""Cast überträgt an das Ziel `twitch` aus `StreamingTargets`. Der Knopf
Quelle legt fest, was gesendet wird:""")
table(["Quelle", "Inhalt"], [
    ["Ultimate", "Das Bild des Ultimate 64, mit Overlay und Kameras."],
    ["Screen", "Der ganze Bildschirm des Rechners."],
    ["ein Fenster", "Ein einzelnes Fenster; die Liste zeigt alle offenen."],
], [0.2, 0.8])
p("""Ein Wechsel der Quelle während der Übertragung startet sie mit der
neuen Quelle neu.""")
h2("Overlay")
p("""Das Overlay ist ein PNG in 1920 × 1080 mit einem durchsichtigen
Bereich, in dem das Ultimate-Bild erscheint. `Overlay` in der Konfiguration
nennt die Datei und Lage und Größe des Bildes darin. Der Knopf Overlay
schaltet es für Übertragung und Aufnahme ein und aus.""")
h2("USB-Kameras")
p("""Unter `Cameras` lassen sich beliebig viele Webcams einrichten. Sie
werden unter dem Overlay eingeblendet; das Overlay braucht an ihrer Stelle
also ein durchsichtiges Fenster. Der Knopf Kameras schaltet jede einzeln
ein; eine laufende Kamera zeigt ein Vorschaubild unter den
Gerätekarten.""")
bullets(
    "`DeviceID` muss dem Gerätenamen genau entsprechen. Unter Windows listet "
    "`ffmpeg -list_devices true -f dshow -i dummy` die Kameras.",
    "`CaptureWidth`, `CaptureHeight`, `Framerate` und `InputFormat` sind freiwillig. "
    "Liefert eine Kamera kein Bild, hilft oft `InputFormat: mjpeg` mit einer Auflösung, "
    "die sie anbietet.",
)

part("Teil II — Referenz", "Die Konfigurationsdatei und alle Befehle der "
     "Kommandozeile und des Terminal-Modus")

# ---- 7 Konfiguration ----------------------------------------------------------

h1("Die Konfigurationsdatei")
p("""`.go64u.yaml` liegt im Programmordner oder im Ordner, den
`GO64U_CONFIG_PATH` nennt.""")
h2("Geräte")
p("Je Gerät ein Eintrag unter `Devices`; sein Schlüssel ist der Name für `--device`.")
table(["Feld", "Werte", "Bedeutung"], [
    ["`Description`", "Text", "Name auf der Gerätekarte und im Testbild."],
    ["`IsDefault`", "`true`, `false`", "Das beim Start ausgewählte Gerät."],
    ["`IfOnlineAutostart`", "`true`, `false`", "Bild und Ton starten von selbst, "
     "sobald das Gerät online geht."],
    ["`CrtMode`", "`off`, `lite`, `crt`, `tv`", "Bildeffekt beim Start. Standard `off`; "
     "`true` bedeutet `crt`."],
    ["`HiresMode`", "`true`, `false`", "Mittelt je zwei Halbbilder (Interlace)."],
    ["`SoundAnalyzer`", "`wave`, `spectrum`", "Tonanzeige beim Start. Standard `wave`."],
    ["`IpAddress`", "Adresse", "IP-Adresse des Ultimate 64. Die Suche aktualisiert "
     "sie, wenn ein an seiner `UniqueId` bekanntes Gerät eine neue hat."],
    ["`UniqueId`", "Text", "Die Kennung, die das Gerät meldet. Von der Suche "
     "eingetragen; an ihr erkennt sie das Gerät unter neuer Adresse wieder."],
    ["`VideoPort`, `AudioPort`, `DebugPort`", "Zahl", "Die Ports, an die das Gerät "
     "sendet; je Gerät verschieden. Fehlen sie oder sind sie doppelt vergeben, "
     "ersetzt go64u sie beim Start durch einen freien Block."],
], [0.3, 0.24, 0.46])
h2("Allgemeine Einstellungen")
table(["Feld", "Bedeutung"], [
    ["`ScreenshotFolder`, `RecordingFolder`, `DumpFolder`, `DownloadFolder`",
     "Ordner für Bildschirmfotos, Aufnahmen, Speicherauszüge und Downloads."],
    ["`StreamingTargets`", "Name und RTMP-Adresse je Plattform, etwa "
     "`twitch: rtmp://live.twitch.tv/app/<Schlüssel>`."],
    ["`VirtualKeyboardActive`", "`true` zeigt die virtuelle Tastatur gleich beim Start."],
    ["`RecordSplit`", "`true`: der Aufnahme-Knopf schreibt Bild und Ton in zwei "
     "Dateien (Kapitel 6)."],
    ["`DisableAutoScan`", "`true`: keine Gerätesuche beim Start des Monitorfensters "
     "(Kapitel 3)."],
    ["`Password`", "Das Netzwerk-Passwort des Ultimate, falls dort eines gesetzt ist."],
    ["`LogLevel`", "Ausführlichkeit der FFmpeg-Meldungen; `debug` gibt zusätzlich "
     "Messwerte des Monitors aus."],
    ["`ResourceUrl`, `DatabaseClient`", "Die Datenbank für den Befehl `query`."],
], [0.42, 0.58])
h2("Overlay und Kameras")
code("""Overlay:
  ImagePath: C:/stream/overlay.png   # 1920x1080, Bildbereich durchsichtig
  X: 160
  Y: 100
  WIDTH: 1536
  HEIGHT: 1088
Cameras:
  webcam:                       # der Name in der Kameraliste
    DeviceID: "HD WebCam"       # genauer Gerätename (dshow / v4l2)
    X: 980                      # Lage im Ausgabebild 1280x720
    Y: 60
    WIDTH: 280
    HEIGHT: 210
    InputFormat: mjpeg          # freiwillig, wie CaptureWidth/-Height, Framerate""")

# ---- 8 Befehle ----------------------------------------------------------

h1("Befehle")
p("""Jeder Befehl lässt sich als `go64u <befehl>` aufrufen oder im
Terminal-Modus eingeben. Er geht an das Standardgerät oder an das mit
`--device` (`-d`) genannte.""")
h2("Maschine")
table(["Befehl", "Wirkung"], [
    ["`devices`", "Zeigt die eingerichteten Geräte."],
    ["`info`", "Zeigt Angaben zum Gerät."],
    ["`online`", "Prüft, ob das Gerät antwortet."],
    ["`scan`", "Sucht im lokalen Netz nach Ultimate-Geräten und listet sie als "
     "`[NEW]` (eingetragen, mit seinen Ports), `[MOVED]` (Adresse aktualisiert) oder "
     "`[KNOWN]` (Kapitel 3)."],
    ["`reset`", "Setzt die Maschine zurück; die Einstellungen bleiben."],
    ["`reboot`", "Startet neu: richtet das Modul neu ein und setzt zurück."],
    ["`pause`, `resume`", "Hält die CPU an und setzt sie fort."],
    ["`poweroff`", "Schaltet das Gerät aus (meist ohne Antwort)."],
    ["`togglemenu`", "Öffnet und schließt das Menü des Ultimate."],
    ["`message [text] [x] [y]`", "Schreibt einen Text an eine Bildschirmposition."],
    ["`readmem [adresse]`", "Liest Speicher. `--length`/`-l` Länge (Standard 1), "
     "`--output`/`-o` Dateiname (Standard `output.bin`), `--type`/`-t` `file` oder `bin`."],
    ["`writemem [adresse] [wert]`", "Setzt ein Byte (POKE): Wert 00–ff, Adresse 0–ffff."],
], [0.34, 0.66])
h2("Programme, Module und Laufwerke")
table(["Befehl", "Wirkung"], [
    ["`run [datei] [adresse]`", "Lädt ein Programm per DMA und startet es."],
    ["`load [datei] [adresse]`", "Lädt ein Programm, ohne es zu starten."],
    ["`crt [datei]`", "Lädt ein Modul und startet es."],
    ["`mount [laufwerk] [datei]`", "Legt ein Disk-Image (d64/g64/d71/g71/d81) ein."],
    ["`unmount [laufwerk]`", "Nimmt das Disk-Image heraus."],
    ["`drives`", "Zeigt die Laufwerke."],
    ["`ls [pfad/disk-image]`", "Listet Dateien des Ultimate (USB-Stick, SD-Karte, "
     "Disk-Images). `--filter`/`-f` Muster wie `*.prg`, `--memaddress`/`-m` zeigt "
     "die Startadresse."],
], [0.34, 0.66])
h2("Bild und Ton")
table(["Befehl", "Wirkung"], [
    ["`video start`, `video stop`", "Startet und beendet den Bildstrom."],
    ["`audio start`, `audio stop`", "Startet und beendet den Tonstrom."],
    ["`debug start`, `debug stop`", "Startet und beendet den Debug-Strom; Bild und Ton "
     "werden dafür angehalten."],
    ["`screenshot`", "Speichert ein Bildschirmfoto. `--scale` Größe in Prozent "
     "(Standard 100)."],
    ["`screenmem`", "Zeigt D011, D016, D018 und die Speicherbank des VIC."],
], [0.34, 0.66])

# ---- 9 Terminal ----------------------------------------------------------

h1("Der Terminal-Modus")
p("""`go64u --terminal` öffnet eine Eingabezeile, die alle Befehle aus
Kapitel 8 annimmt und sich das aktuelle Gerät und Verzeichnis merkt. Diese
Befehle gibt es nur dort:""")
table(["Befehl", "Wirkung"], [
    ["`device [name]`", "Wechselt das Gerät; ohne Namen zeigt es das aktuelle."],
    ["`cd [pfad/disk-image]`", "Wechselt das Verzeichnis auf dem Ultimate."],
    ["`asc`", "Tonsteuerung: Gerät wählen, Ton abspielen und anhalten."],
    ["`stream`", "Überträgt an eine Plattform. `--target` Name aus `StreamingTargets`, "
     "`--record` nimmt zusätzlich auf (`audio`, `video`, `both` oder `split` für getrennte Video- und Audiodatei), `--no-overlay` "
     "lässt das Overlay weg (`stream`, `record`, `both`)."],
    ["`query`", "Sucht in der Datenbank; ohne Angaben nach Disk-Images des "
     "laufenden Jahres."],
    ["`quit`", "Beendet das Programm."],
], [0.3, 0.7])
h2("Die Datenbanksuche")
p("`query` filtert mit diesen Optionen und öffnet danach eine eigene Eingabezeile.")
table(["Option", "Filter"], [
    ["`--name`, `--group`, `--handle`", "Name, Gruppe, Handle"],
    ["`--category`, `--subcat`, `--repo`", "Kategorie, Unterkategorie, Quelle"],
    ["`--year`, `--latest`", "Jahr (Standard: das laufende), Monat"],
    ["`--rating`, `--type`", "Bewertung, Dateityp"],
    ["`--offset`, `--limit`", "Erster Treffer und Anzahl (Standard 80)"],
    ["`--ignoreDefaults`", "Ohne die Standardfilter"],
    ["`--get`", "Lädt die Dateien herunter"],
], [0.42, 0.58])
table(["Befehl in der Suche", "Wirkung"], [
    ["`category`", "Zeigt die Kategorien."],
    ["`filter`", "Zeigt und setzt die Filter."],
    ["`list`", "Listet die Treffer."],
    ["`quit`", "Verlässt die Suche."],
], [0.3, 0.7])

# ---- 10 Probleme ----------------------------------------------------------

h1("Wenn etwas nicht geht")
table(["Beobachtung", "Abhilfe"], [
    ["Die Statusanzeige bleibt rot.", "IP-Adresse prüfen; das Gerät muss eingeschaltet "
     "und im selben Netz sein."],
    ["Testbild statt Live-Bild, obwohl das Gerät grün ist.", "Play drücken und prüfen, "
     "ob Bild (das Auge) eingeschaltet ist. Bei mehreren Geräten müssen die Ports "
     "verschieden sein; doppelte korrigiert go64u beim Start und meldet es in der "
     "Konsole."],
    ["Ein Gerät fehlt bei den Karten.", "Suchen drücken. Es muss eingeschaltet und im "
     "selben Netz sein; mit Netzwerk-Passwort muss `Password` passen."],
    ["Ein Gerät erscheint nach einem Adresswechsel doppelt.", "Seine Firmware meldet "
     "keine Kennung, oder der erste Eintrag hat noch keine `UniqueId`. Den Eintrag "
     "mit der alten Adresse aus der Konfigurationsdatei entfernen."],
    ["Kein Ton.", "Zu hören ist nur das ausgewählte Gerät. Prüfen, ob der Ton-Knopf "
     "eingeschaltet ist und welches Ausgabegerät der Rechner gerade benutzt."],
    ["Die Tastatur lässt sich nicht einblenden.", "Sie ist nur wählbar, solange ein "
     "Gerät erreichbar ist."],
    ["Im Effekt `lite` oder `tv` sind keine Rasterzeilen zu sehen.", "Das Feld ist zu "
     "klein; den Monitor vergrößern."],
    ["Cast startet nicht.", "In `StreamingTargets` muss ein Ziel `twitch` stehen; die "
     "Maschine muss laufen (Play)."],
    ["Das Bild ruckelt leicht.", "Der C64 liefert rund 50 Bilder je Sekunde. Flüssig "
     "wird es nur, wenn der Bildschirm mit 50 Hz läuft."],
], [0.4, 0.6])
