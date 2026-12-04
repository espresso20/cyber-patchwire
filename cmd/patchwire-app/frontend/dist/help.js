/* PatchWire field guide: the Help pages as data.
 *
 * One array of { id, shard, group, title, body }. body is a small HTML string:
 *   <p>, <ol>, <ul>, <li>, <strong>, <span class="chip"> for a name on screen,
 *   <a href="#saves"> to open a screen, <a href="#help/<id>"> to open a page,
 *   <div class="hp-call tip|warn|danger"><span class="hp-ctag">TAG</span><div>text</div></div>.
 * Nothing here is fetched and nothing runs, so the same text can be exported to a wiki.
 * Every statement was checked against the code. Re-check the code before changing a claim.
 */
const HELP_PAGES = [
  {
    id: "jacking-in",
    shard: "01",
    group: "START HERE",
    title: "Jacking in",
    body: `
<p class="hp-lead">PatchWire installs redscript mods and archive mods into Cyberpunk 2077 on the Mac.</p>
<p>Some mods come with the app, and you can add others from Nexus. PatchWire doesn't modify the game's program file (<span class="chip">Cyberpunk2077.app</span>) or your Steam settings, and you start the game through Steam as usual. <a href="#help/reset-and-uninstall">Reset and uninstall</a> explains how to remove what PatchWire added.</p>
<h3>Setting up</h3>
<p>Open <a href="#setup" class="hp-go">Setup</a> and work through the steps in order. A step marked <span class="chip">Needed</span> or <span class="chip">Blocked</span> expands to show a button.</p>
<ol>
<li><strong>Game found.</strong> Click <span class="chip">Find the game</span>, then <span class="chip">Use this folder</span>. If no folder is found, click <span class="chip">Choose a folder</span> and select your Cyberpunk 2077 folder.</li>
<li><strong>Game version.</strong> PatchWire has been tested with version 2.5.0 only. Other versions show Needed; mods may still work on them.</li>
<li><strong>redscript compiler.</strong> Click <span class="chip">Install redscript</span>. PatchWire shows what it will download and downloads nothing until you click <span class="chip">Download and install</span>.</li>
<li><strong>Stock script backup.</strong> Click <span class="chip">Build now</span>. The first build copies the game's original scripts so PatchWire can restore them later.</li>
<li><strong>Skip the 'press any key' screen</strong> (optional). Click <span class="chip">Copy</span>, then paste <span class="chip nw">-skipStartScreen</span> into the game's Launch Options in Steam. PatchWire doesn't change Steam settings.</li>
<li><strong>Choose your mods.</strong> This step is always Done and lists the mods that are switched on. To change them, go to <a href="#mods" class="hp-go">Mods</a>.</li>
<li><strong>Mods built.</strong> After you choose your mods, click <span class="chip">Build now</span>.</li>
</ol>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>The number next to Setup in the sidebar is how many steps are unfinished.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Installing redscript downloads it from GitHub, so that step needs an internet connection. PatchWire also goes online to check for a newer redscript release in Setup, and to ask Nexus Mods about updates if you add a Nexus key.</div></div>
`
  },
  {
    id: "build-then-launch",
    shard: "02",
    group: "START HERE",
    title: "Build, then launch",
    body: `
<p class="hp-lead">Changes you make in PatchWire reach the game when you build.</p>
<p>A build compiles the mods you've switched on and copies them into the game. Switches you flip, sliders you move, and mods you install, update or remove all wait for the next build.</p>
<ol>
<li>Make your changes on <a href="#mods" class="hp-go">Mods</a>.</li>
<li>Check the strip at the top. <span class="chip">BUILD PENDING</span> means the game doesn't match your changes yet.</li>
<li>Click <span class="chip">Build</span>. If nothing changed, PatchWire tells you and skips the build.</li>
<li>Click <span class="chip">Launch</span> to start the game.</li>
</ol>
<p>If anything changed, <span class="chip">Launch</span> builds before it starts the game through Steam, so you don't have to click Build first. If that build fails, the game doesn't start.</p>
<p>After a successful build, the <span class="chip">What changed</span> card lists what is different from the build before it: mods added or removed, settings changed from one value to another, downloaded mods with a new version, and your own mods you edited. The first build says how many mods are enabled. The build log of the last build, under <a href="#logs" class="hp-go">Logs</a>, shows the same list, and <span class="chip">patchwire build</span> prints it in the terminal.</p>
<p>After a game update, Build and Launch stop until you finish the <span class="chip">Game update</span> step in Setup. See <a href="#help/after-a-game-update">After a game update</a>.</p>
<p>The <span class="chip">Build</span> box in the strip shows <span class="chip">OK</span> after a successful build, <span class="chip">FAILED</span> after a failed one, and <span class="chip">NONE</span> until you've built once.</p>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>When a build fails, open <a href="#doctor" class="hp-go">Doctor</a> and read the red lines in the last build log. <a href="#help/doctor-and-fixing-problems">Doctor and fixing problems</a> has more on reading Doctor.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>If a change breaks a build or the game, click <span class="chip">Undo to last working build</span> on Mods. See <a href="#help/profiles-and-undo">Profiles and undo</a>.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>PatchWire backs up your saves before each build. See <a href="#help/save-backups">Save backups</a>.</div></div>
`
  },
  {
    id: "updating-patchwire",
    shard: "03",
    group: "START HERE",
    title: "Updating PatchWire",
    body: `
<p class="hp-lead">When a newer PatchWire is released, <span class="chip">UPDATE AVAILABLE</span> appears in the strip at the top. Click it to read about the update and install it.</p>
<h3>Installing an update</h3>
<ol>
<li>Click <span class="chip">UPDATE AVAILABLE</span>. <a href="#settings/about" class="hp-go">Settings</a> opens at About, which shows the new version, its release date, the size of the download and the release notes. <span class="chip">View on GitHub</span> opens the release page in your browser.</li>
<li>Click <span class="chip">Update now</span>, then <span class="chip">Download and install</span>. <span class="chip">Not now</span> closes the question and changes nothing.</li>
<li>PatchWire downloads the update. A bar shows the progress, and <span class="chip">Cancel</span> stops it.</li>
<li>PatchWire checks the download. When every check passes, PatchWire closes and opens again as the new version. Your old copy goes to the Trash, so it stays there until you empty it.</li>
</ol>
<p>The pill stays in the strip until you install the update, whether or not you click <span class="chip">Update now</span>.</p>
<h3>What PatchWire checks</h3>
<p>PatchWire installs the download only if all four checks pass, in this order:</p>
<ol>
<li>The signature on the app is intact.</li>
<li>The app was signed by the same developer as the copy you are running.</li>
<li>macOS accepts the app as notarised by Apple.</li>
<li>The version inside the app matches the release.</li>
</ol>
<p>If a check fails, PatchWire deletes the download, installs nothing and tells you which check failed. PatchWire downloads only over HTTPS, and it refuses a file larger than 100 MB.</p>
<p>PatchWire doesn't start the update while a build or a search for a broken mod is running. Wait for it to finish, or cancel the search, and click <span class="chip">Update now</span> again.</p>
<h3>When PatchWire can't install it for you</h3>
<ul>
<li>If PatchWire can't write to the folder it runs from, it checks the download and shows the new PatchWire in Finder. Drag PatchWire into Applications, replacing the old one.</li>
<li>A copy of PatchWire that you built yourself has no signing identity to compare against, so it can't check a download. The button reads <span class="chip">Download</span>. PatchWire saves the zip in the <span class="chip">updates</span> folder of its data folder and shows it in Finder. You open the zip and drag PatchWire into Applications yourself.</li>
<li>A release that has no app zip for your Mac still shows the pill. <span class="chip">Update now</span> is off, and <span class="chip">View on GitHub</span> opens the release.</li>
<li>A development build, one made from a checkout between releases, never offers updates. About says <span class="chip">Development build: updates are off.</span></li>
</ul>
<h3>When PatchWire checks</h3>
<p>While <span class="chip">Check for PatchWire updates</span> is on, PatchWire asks GitHub for the latest release when it starts, if it hasn't asked in the last 24 hours. The window doesn't wait for the answer. The request goes to api.github.com without signing in. PatchWire adds its own version number to it and nothing else.</p>
<p>Click <span class="chip">Check now</span> to ask at once. Turning the switch off stops the automatic check and keeps what an earlier check found. If GitHub has no release information, PatchWire shows nothing and writes at most one line a day to the activity log.</p>
<h3>In Terminal</h3>
<p><span class="chip">patchwire version</span> prints the version. <span class="chip">patchwire version --check</span> asks GitHub and prints the latest version and its release page. Terminal never installs an update.</p>
`
  },
  {
    id: "using-the-keyboard",
    shard: "04",
    group: "START HERE",
    title: "Using the keyboard",
    body: `
<p class="hp-lead">Every button, switch, chip and tab takes Tab in the order it appears on the screen, and Space or Return presses it.</p>
<h3>Moving between screens</h3>
<p>Hold <span class="chip nw">&#8984;</span> and press a number to open a screen from the sidebar.</p>
<table class="hp-table">
<thead><tr><th>Keys</th><th>Screen</th></tr></thead>
<tbody>
<tr><td><span class="chip nw">&#8984;1</span></td><td>Mods</td></tr>
<tr><td><span class="chip nw">&#8984;2</span></td><td>Setup</td></tr>
<tr><td><span class="chip nw">&#8984;3</span></td><td>Doctor</td></tr>
<tr><td><span class="chip nw">&#8984;4</span></td><td>Saves</td></tr>
<tr><td><span class="chip nw">&#8984;5</span></td><td>Logs</td></tr>
<tr><td><span class="chip nw">&#8984;6</span></td><td>Settings</td></tr>
<tr><td><span class="chip nw">&#8984;7</span></td><td>Help</td></tr>
</tbody>
</table>
<h3>Search and closing</h3>
<table class="hp-table">
<thead><tr><th>Key</th><th>What it does</th></tr></thead>
<tbody>
<tr><td><span class="chip nw">/</span></td><td>Moves the cursor to the search box on Mods, Saves, Logs or Help.</td></tr>
<tr><td><span class="chip nw">Esc</span></td><td>Closes the profile menu. On Mods, it also closes the panel in the detail column and selects the first mod.</td></tr>
</tbody>
</table>
<h3>Tabs</h3>
<p>On Logs, and in the Add mods panel, the left and right arrow keys move between the tabs.</p>
`
  },
  {
    id: "tuning-the-built-in-chrome",
    shard: "05",
    group: "MODS",
    title: "Tuning the built-in chrome",
    body: `
<p class="hp-lead">Most mods that come with PatchWire have settings you can change.</p>
<ol>
<li>Open <a href="#mods" class="hp-go">Mods</a>. Every mod under <span class="chip">Built in</span> and <span class="chip">Downloaded</span> has a switch. When you switch a mod off, PatchWire keeps its settings for when you switch it back on.</li>
<li>Click a mod's name to see its settings. Drag a slider, or use the switch on an on/off setting. The large number is the current value, and the yellow tick on the slider marks the default.</li>
<li>Some settings show <span class="chip">In game</span> lines that describe what the value does while you play, and a tag such as <span class="chip">NORMAL</span> or <span class="chip">STRONG</span> that rates how big the change is.</li>
<li>To undo your change to one setting, click <span class="chip">Reset to default</span>. The button shows the default value.</li>
<li>Click <span class="chip">Build</span>.</li>
</ol>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Until you build, the game keeps the old values and the strip shows <span class="chip">BUILD PENDING</span>.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>PatchWire stores your values in its own settings file and never edits the mod files.</div></div>
`
  },
  {
    id: "profiles-and-undo",
    shard: "06",
    group: "MODS",
    title: "Profiles and undo",
    body: `
<p class="hp-lead">A profile is a named list of which mods are on and what every setting is set to.</p>
<p>Keep one profile for each way you play. Switching takes a click, and you build once afterward.</p>
<h3>Saving and switching</h3>
<ol>
<li>Set your mods and settings on <a href="#mods" class="hp-go">Mods</a>.</li>
<li>Click <span class="chip">Save as&hellip;</span>, type a name of up to 40 characters, and click <span class="chip">Save</span>. The profile becomes the active one, and its name shows above the mod list.</li>
<li>To switch, open the profile menu above the mod list and pick another profile. PatchWire lists what would change. Click <span class="chip">Apply</span>.</li>
<li>Click <span class="chip">Build</span>.</li>
</ol>
<p>Applying a profile turns on the mods it lists as on, turns off every other mod, and sets each setting to the profile's value. A value outside a setting's range is moved to the nearest allowed value. Applying never builds.</p>
<p>When you change a mod or a setting after applying or saving, a dot and the word <span class="chip">edited</span> appear next to the name. The profile file stays as it was until you click <span class="chip">Save</span>, which writes the current setup into the active profile.</p>
<p>Profile names are unique without regard to capital letters. <span class="chip">Manage profiles</span> in the menu opens a panel where you can apply, rename, duplicate, export and delete profiles. Delete asks for a second click, and the button goes away after 5 seconds.</p>
<h3>Undoing a bad change</h3>
<p>After every successful build, PatchWire keeps the mods and settings that built as the last working build. A failed build doesn't replace it.</p>
<ol>
<li>Click <span class="chip">Undo to last working build</span> above the mod list. The button is greyed out until a build has succeeded.</li>
<li>Read what would change and click <span class="chip">Apply</span>.</li>
<li>Click <span class="chip">Build</span>.</li>
</ol>
<h3>Sharing a profile</h3>
<p><span class="chip">Export</span> writes a <span class="chip nw">.patchwire-profile</span> file. It holds mod names, versions, Nexus ids and settings. It holds no mod files and no folder paths.</p>
<p><span class="chip">Import&hellip;</span> in the panel shows what the file would do before it saves anything: the mods it would switch on and off, the settings it would change, and the mods it uses that you haven't installed, with an <span class="chip">Open on Nexus</span> link when the file has a Nexus id. Mods and settings PatchWire doesn't know are skipped and listed. Click <span class="chip">Save as profile</span> to keep it. The preview also says how many notes and tags the file would add. Nothing changes in your mods until you apply it.</p>
<p>If a profile uses a downloaded mod you haven't installed, applying it skips that mod and lists it. Install the mod (see <a href="#help/adding-mods-from-nexus">Adding mods from Nexus</a>), then apply the profile again.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Profiles are files in the <span class="chip">profiles</span> folder in PatchWire's data folder. In the installed app that is <span class="chip">~/Library/Application Support/PatchWire</span>. The terminal command is <span class="chip nw">patchwire profile</span>.</div></div>
`
  },
  {
    id: "adding-mods-from-nexus",
    shard: "07",
    group: "MODS",
    title: "Adding mods from Nexus",
    body: `
<p class="hp-lead">You download mods from Nexus yourself. PatchWire checks each file and installs it if it can run on the Mac version of the game.</p>
<ol>
<li>On <a href="#mods" class="hp-go">Mods</a>, click <span class="chip">Add mods</span>. The first time, PatchWire asks where you keep downloaded mods. Click <span class="chip">Create Downloads › Cyberpunk Mods</span> to make a new folder, or <span class="chip">Choose a folder</span> to use one you already have. PatchWire looks only in this folder.</li>
<li>On the mod's Nexus page, click <span class="chip">Manual Download</span> and save the file in your mods folder. PatchWire reads <span class="chip">.zip</span>, <span class="chip">.7z</span> and <span class="chip">.rar</span> files.</li>
<li>Click <span class="chip">Add mods</span> again, or <span class="chip">Look again</span> if the panel is already open. PatchWire shows a card for each file, with either <span class="chip">Install</span> or <span class="chip">Can't install</span> and the reason. <span class="chip">What's inside</span> lists the files in the download. A green, amber or red badge on a card is a result players reported for that mod. <a href="#help/the-works-on-mac-list">The works-on-Mac list</a> explains the badges.</li>
<li>Click <span class="chip">Install</span>. The mod appears under <span class="chip">Downloaded</span> in the Mods list.</li>
<li>Click <span class="chip">Build now</span> in the green message, or click Build or Launch in the strip.</li>
</ol>
<h3>Dropping a file on the window</h3>
<p>You can also drag a mod file from any folder onto the PatchWire window. PatchWire checks it straight away and shows its card under <span class="chip">Dropped</span>.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Keep Cyberpunk mods in their own folder. If you choose your main Downloads folder, PatchWire lists only files with Nexus-style names.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Install doesn't change the game. The mod goes in at your next build. <a href="#help/what-works-on-mac">What works on Mac</a> explains why a card might say Can't install.</div></div>
`
  },
  {
    id: "what-works-on-mac",
    shard: "08",
    group: "MODS",
    title: "What works on Mac",
    body: `
<p class="hp-lead">PatchWire installs redscript mods and archive mods. It refuses mods that need a PC framework such as Cyber Engine Tweaks or RED4ext, because those frameworks inject code into the game and the Mac version can't load them.</p>
<h3>Mods that install</h3>
<ul>
<li>Redscript mods are script files (<span class="chip">.reds</span>). PatchWire compiles them into the game.</li>
<li>Archive mods are <span class="chip">.archive</span> files. PatchWire copies them into the game's <span class="chip">archive/Mac/mod</span> folder. They have been tested in the game on version 2.5.0.</li>
<li>A download that contains both kinds installs too. Its card says <span class="chip">mixed</span>.</li>
</ul>
<h3>Mods that are refused</h3>
<p><strong>Cyber Engine Tweaks.</strong> A Windows tool that hooks into the running game. Its mods are Lua scripts (<span class="chip">.lua</span>).</p>
<p><strong>RED4ext.</strong> A Windows plugin loader. Downloads that contain Windows plugins (<span class="chip">.dll</span>) or a <span class="chip">red4ext</span> folder need it.</p>
<p><strong>ArchiveXL.</strong> Needs those Windows plugins. Its mods contain <span class="chip">.xl</span> files.</p>
<p><strong>TweakXL.</strong> Also needs those Windows plugins. Its mods contain tweak files (<span class="chip">.yaml</span>, <span class="chip">.yml</span> or <span class="chip">.tweak</span>) or an <span class="chip">r6/tweaks</span> folder.</p>
<p><strong>Codeware.</strong> A script library that other redscript mods use. It isn't available on the Mac. PatchWire reads each script without running it and refuses mods whose scripts use Codeware.</p>
<p><strong>Mod Settings.</strong> An in-game settings menu that isn't available on the Mac. PatchWire detects it the same way as Codeware.</p>
<p><strong>REDmod.</strong> The PC game's mod format, identified by a <span class="chip">mods/name/info.json</span> file. The Mac version doesn't support it.</p>
<p><strong>Programs.</strong> Files such as <span class="chip">.exe</span>, <span class="chip">.asi</span>, <span class="chip">.dylib</span>, <span class="chip">.so</span> or an app bundle. PatchWire doesn't install programs.</p>
<p><strong>Anything else.</strong> PatchWire also refuses a download that contains files it doesn't recognise, has no usable scripts or archives, unpacks to more than 200 MB or more than 5,000 files, or is unsafe to unpack (links, or paths that point outside the folder). Files that aren't Cyberpunk mods are listed under <span class="chip">Not Cyberpunk mods</span>.</p>
<h3>Checking a mod before you download it</h3>
<p>On the mod's Nexus page, open the <span class="chip">Requirements</span> tab. A mod that needs only redscript, or nothing, usually works. If the tab lists Cyber Engine Tweaks, RED4ext, ArchiveXL, TweakXL, Codeware or Mod Settings, PatchWire won't install it. A redscript requirement is fine, because Setup installs redscript.</p>
<p>To check the files themselves, open <span class="chip">Add mods</span>, then <span class="chip">Works on Mac</span>, paste a Nexus link or mod id into <span class="chip">Check a Nexus mod</span> and click <span class="chip">Check files</span>. PatchWire reads the file list Nexus keeps for each file and judges it with the same check as Add mods. Nothing is downloaded, and it needs your Nexus key from <a href="#settings/nexus" class="hp-go">Settings</a>. Nexus has no file list for some older files, and those show <span class="chip">Unknown</span>. A file can still turn out differently once you add it, because PatchWire only reads a script's contents then, to look for Codeware and Mod Settings. In Terminal, <span class="chip nw">patchwire nexus check 12507</span> does the same.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>The Requirements tab is a quick check. PatchWire's check of the file itself decides, and it never runs anything in the file.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>You can't override Can't install. A refused mod wouldn't run on the Mac version of the game.</div></div>
`
  },
  {
    id: "the-works-on-mac-list",
    shard: "09",
    group: "MODS",
    title: "The works-on-Mac list",
    body: `
<p class="hp-lead">Most Nexus mods don't work on the Mac game. The list shows results that players reported for the mods people have tried. A listed result is what players reported. It isn't a guarantee.</p>
<p>To browse the list, click <span class="chip">Mods</span>, then <span class="chip">Add mods</span>, then the <span class="chip">Works on Mac</span> tab. Each row shows a mod's name, its badge, the game version it was tested on and the date, and any notes players wrote. Search by name or Nexus id, or filter by result. <span class="chip">Open on Nexus</span> takes you to the mod's page.</p>
<h3>Reading the badges</h3>
<p>PatchWire matches the list to your mods by Nexus id. A mod with a listed result shows a badge on its card in <span class="chip">Add mods</span>, on its row under <span class="chip">Downloaded</span>, and at the top of its panel. A mod with no result shows nothing.</p>
<ul>
<li><span class="chip">WORKS ON MAC</span> and a game version, in green. Players ran it on that game version and it worked.</li>
<li><span class="chip">PARTLY WORKS</span>, in amber. Some of it worked. The notes say what.</li>
<li><span class="chip">BROKEN ON MAC</span>, in red. Players ran it and it didn't work.</li>
</ul>
<p>The notes appear below <span class="chip">What's inside</span> on a card, and below the badge in the mod's panel. Hover over a badge to see the game version and the day it was tested.</p>
<p>A badge doesn't change what you can install. PatchWire's own check of the file decides, so a mod marked <span class="chip">BROKEN ON MAC</span> still installs if the check passes, and a mod with no badge can still be refused. See <a href="#help/what-works-on-mac">What works on Mac</a>.</p>
<h3>Reporting a result</h3>
<ol>
<li>On <a href="#mods" class="hp-go">Mods</a>, click the mod under <span class="chip">Downloaded</span>. The mod needs a Nexus id, which comes from the file name Nexus gives the download.</li>
<li>Under <span class="chip">Report a result</span>, click <span class="chip">It works</span>, <span class="chip">Partly works</span> or <span class="chip">Doesn't work</span>.</li>
<li>Your browser opens a new issue on GitHub. The form already has the mod's name, Nexus id and version, the result, the game version, the PatchWire version and the kind of mod (redscript, archive or mixed). Add what you saw in <span class="chip">Notes</span> and submit it.</li>
</ol>
<p>PatchWire puts no file paths, user names or other details about your Mac in the form. It sends nothing itself. Nothing reaches GitHub until you submit the issue, and you need a GitHub account to do that.</p>
<p>The maintainer adds a result to the list only when he can reproduce it, or when two different players report the same result. A report you submit can take a while to appear, and some never do.</p>
<h3>Getting new results</h3>
<p>The list is built into PatchWire. While <span class="chip">Download the works-on-Mac list</span> is on in <a href="#settings" class="hp-go">Settings</a>, PatchWire also downloads the newest copy from the PatchWire repository on GitHub when it starts, if the last download was more than 24 hours ago. That is one request, and it waits at most 5 seconds. PatchWire uses whichever copy has the later date. If GitHub has no list to give, PatchWire keeps the one it has and says nothing.</p>
<p>With the switch off, PatchWire uses the list built into your version, and updating PatchWire brings a newer one.</p>
<h3>In Terminal</h3>
<p><span class="chip nw">patchwire compat</span> prints the list, and <span class="chip nw">patchwire compat 4321</span> prints one mod's entry by its Nexus id. They read the built-in list and the copy the app last downloaded, and make no request.</p>
<p><span class="chip nw">patchwire compat report pretty-mod works</span> builds the report for a downloaded mod, prints the address and asks before it opens your browser. Replace <span class="chip nw">pretty-mod</span> with the mod's name from <span class="chip nw">patchwire mods list</span>, and <span class="chip nw">works</span> with <span class="chip nw">partly</span> or <span class="chip nw">broken</span> as needed.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>A result is for one game version. PatchWire has been tested with 2.5.0 only, so a result from another version may not match what you see.</div></div>
`
  },
  {
    id: "updating-and-removing-mods",
    shard: "10",
    group: "MODS",
    title: "Updating and removing mods",
    body: `
<p class="hp-lead">To update a mod, download the new version into your mods folder. To remove one, use Remove and then build.</p>
<h3>Updating a mod</h3>
<ol>
<li>On the mod's Nexus page, click <span class="chip">Manual Download</span> for the new version and save it in your mods folder.</li>
<li>On <a href="#mods" class="hp-go">Mods</a>, click <span class="chip">Add mods</span>. The new file's card shows <span class="chip">Update</span> and the version it replaces.</li>
<li>Click <span class="chip">Update</span>. The mod stays switched on or off, as it was.</li>
<li>Click <span class="chip">Build now</span>.</li>
</ol>
<p>PatchWire matches a new file to an installed mod by the Nexus mod number in the file name. If you rename the file, PatchWire treats it as a different mod. <span class="chip">Installed</span> on a card means you already have that exact file.</p>
<h3>Removing a mod</h3>
<ol>
<li>On <a href="#mods" class="hp-go">Mods</a>, click the mod under <span class="chip">Downloaded</span>.</li>
<li>Click <span class="chip">Remove</span>, then <span class="chip">Confirm remove</span>. The confirm button disappears after 5 seconds.</li>
<li>Click <span class="chip">Build now</span> to take the mod out of the game.</li>
</ol>
<p>Remove deletes PatchWire's copy of the mod. The file you downloaded stays in your mods folder.</p>
<p>With a Nexus key, PatchWire can tell you when a mod has a newer version. See <a href="#help/settings-and-nexus-updates">Settings and Nexus updates</a>.</p>
<h3>Archive files</h3>
<p>A downloaded mod that ships <span class="chip nw">.archive</span> files lists them on its panel under <span class="chip">Archive files</span>. Each file shows how many resources it holds and whether its CRC check passes. If the check fails, the file may be damaged. Download the mod again and add it.</p>
<h3>Notes and tags</h3>
<p>Select any mod on <a href="#mods" class="hp-go">Mods</a> to write a note on it and add tags. The note box saves when you leave it. A note holds up to 500 characters. A mod can have up to 8 tags, each up to 24 letters, digits, spaces or hyphens. PatchWire keeps tags in lower case.</p>
<p>PatchWire keeps notes and tags in its own state folder, not in the mod folder, so a build leaves them alone. Removing a mod does not delete its note or tags. A profile file holds each mod's note and tags. Importing the file adds them to your notes. A mod that already has a note keeps it, and a mod with 8 tags takes no more. A saved profile keeps no notes.</p>
<p>On <a href="#mods" class="hp-go">Mods</a>, the search box above the list matches a mod's title, description, note and tags. The tag menu next to it shows only the mods with that tag. The two filters work together.</p>
<p>In the terminal, <span class="chip">patchwire mods note &lt;mod&gt; [text]</span> shows or sets a note, and <span class="chip">patchwire mods tag &lt;mod&gt; add|remove &lt;tag&gt;</span> adds or removes a tag.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>To stop using a mod for a while, switch it off instead of removing it.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Mods that come with PatchWire can be switched off but not removed.</div></div>
`
  },
  {
    id: "settings-and-nexus-updates",
    shard: "11",
    group: "MODS",
    title: "Settings and Nexus updates",
    body: `
<p class="hp-lead"><a href="#settings" class="hp-go">Settings</a> holds your mods folder, the save backup switch, the game option for censoring nudity, an optional Nexus key, the switch for downloading the works-on-Mac list, how much disk PatchWire uses, and the version of PatchWire you are running.</p>
<h3>Adding a Nexus key</h3>
<p>A Nexus personal API key lets PatchWire ask Nexus Mods whether your downloaded mods have a newer version. You can skip it. Nothing else in PatchWire needs a key.</p>
<ol>
<li>Click <span class="chip">Get your personal API key</span>. Your browser opens the API keys page on Nexus Mods. Sign in there and copy your personal key.</li>
<li>Paste it into the box and click <span class="chip">Save key</span>.</li>
<li>PatchWire checks the key with Nexus Mods. If Nexus accepts it, Settings shows <span class="chip">Signed in as</span> your Nexus name and <span class="chip">Premium</span> or <span class="chip">Free</span>. If Nexus refuses it, PatchWire shows an error and stores nothing.</li>
</ol>
<p>PatchWire keeps the key in your Mac's Keychain, in an item named <span class="chip nw">PatchWire</span> with the account <span class="chip nw">nexus-api-key</span>. It never writes the key to a file or to the activity log, and it never shows the key again after you save it. The key goes only to Nexus Mods. <span class="chip">Remove key</span> deletes it from the Keychain and clears the results of earlier checks.</p>
<h3>Checking for updates</h3>
<p>Click <span class="chip">Check now</span> to ask Nexus Mods about each downloaded mod that has a Nexus id. PatchWire asks about one mod at a time. It sends the mod's Nexus id, your key, and the app's name and version, and nothing else. It stops early if Nexus reports fewer than 100 requests left for the day.</p>
<p>While <span class="chip">Check for mod updates once a day</span> is on, PatchWire also checks when it starts, if the last check was more than 24 hours ago. The window doesn't wait for it. With no key, PatchWire sends nothing.</p>
<p>A mod with a newer version shows <span class="chip">UPDATE</span> and the version on its row, and a number appears next to Mods in the sidebar. Click the mod to read <span class="chip">Version</span> and the number on Nexus, with an <span class="chip">Open the Files tab</span> link. To install it, follow <a href="#help/updating-and-removing-mods">Updating and removing mods</a>.</p>
<p>When both versions are plain numbers such as 1.9 and 1.10, PatchWire flags the update only if Nexus has the higher one. Otherwise any difference counts as an update. A mod whose file has no version is never flagged.</p>
<h3>Downloading the works-on-Mac list</h3>
<p><span class="chip">Download the works-on-Mac list</span> is on by default. It lets PatchWire fetch the newest list of player-reported results from GitHub at start-up, at most once a day. See <a href="#help/the-works-on-mac-list">The works-on-Mac list</a>.</p>
<h3>Censoring nudity</h3>
<p><span class="chip">Censor nudity</span> under <span class="chip">Game options</span> is the same option as Settings &gt; Gameplay in the game's main menu. Change it while the game is closed, because the game rewrites its settings file when it quits and would undo the change. PatchWire refuses while the game runs and keeps a copy of the old file in its backups folder. In Terminal, <span class="chip">patchwire game nudity</span> prints the setting and adding <span class="chip">censor</span> or <span class="chip">uncensor</span> changes it.</p>
<h3>Seeing disk use</h3>
<p>The Storage list shows the size of downloaded mods, save backups, build logs, reports, the staging folder and the stock backups. <span class="chip">Show in Finder</span> shows the folder in Finder.</p>
<p>On a downloaded mod, <span class="chip">Disk use</span> shows what PatchWire stores for it and what it adds to the game folder.</p>
<h3>Deleting old build logs</h3>
<p>Click <span class="chip">Delete build logs older than 30 days</span>. PatchWire says how many logs it will delete and how much space that frees, then waits for <span class="chip">Confirm delete</span>. The button disappears after 5 seconds if you don't click it. The newest build log stays, so Doctor can still explain your last build. PatchWire deletes nothing else from Settings.</p>
<h3>Updating PatchWire</h3>
<p>About shows the version you are running, the <span class="chip">Check for PatchWire updates</span> switch and <span class="chip">Check now</span>. When a newer PatchWire exists, About also shows its release notes and <span class="chip">Update now</span>. <a href="#help/updating-patchwire">Updating PatchWire</a> covers it.</p>
<h3>In Terminal</h3>
<p><span class="chip">patchwire nexus key set</span> reads your key from standard input without showing it, so it never appears in your shell history. <span class="chip">patchwire nexus key remove</span> and <span class="chip">patchwire nexus status</span> do what they say. <span class="chip">patchwire mods updates</span> lists the updates found so far, and adding <span class="chip">--check</span> asks Nexus Mods first. <span class="chip">patchwire storage</span> prints the disk use.</p>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Uninstall doesn't remove your Nexus key. Click <span class="chip">Remove key</span> first if you want it gone from the Keychain.</div></div>
`
  },
  {
    id: "files-you-put-in-yourself",
    shard: "12",
    group: "MODS",
    title: "Files you put in yourself",
    body: `
<p class="hp-lead">PatchWire doesn't change or delete files you copied into the game folder yourself.</p>
<p>Changes made with the <span class="chip nw">patchwire</span> command show up in the app within a moment. You don't need to restart the app.</p>
<h3>Files PatchWire did not place</h3>
<p>In <a href="#doctor" class="hp-go">Doctor</a>, <span class="chip">Files PatchWire did not place</span> lists the files PatchWire didn't put in the game: <span class="chip">.reds</span> files and folders holding them directly in <span class="chip">r6/scripts</span>, and any file in <span class="chip">archive/Mac/mod</span>. Other files in <span class="chip">r6/scripts</span>, such as notes, aren't listed. PatchWire deletes only archive files it placed, so your files stay through builds, Remove, Reset and Uninstall.</p>
<h3>Fixing name clashes</h3>
<ol>
<li>If a download contains an archive with the same name as one of your files, PatchWire won't install it and tells you which file it clashes with. Capital letters don't matter, so <span class="chip">Mod.archive</span> and <span class="chip">mod.archive</span> clash.</li>
<li>If a clash appears later, the build skips that archive and tells you. Your file stays.</li>
<li>To fix a clash, rename or move your own file in Finder, then install or build again.</li>
</ol>
<p>Two mods that would write the same file also clash. PatchWire refuses the second mod and names the first.</p>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>PatchWire doesn't check whether files you added yourself work with the game or with your other mods.</div></div>
`
  },
  {
    id: "writing-your-own-script-mod",
    shard: "13",
    group: "MODS",
    title: "Writing your own script mod",
    body: `
<p class="hp-lead">A script mod is a folder of redscript files that PatchWire builds into the game with your other mods.</p>
<h3>Making the mod</h3>
<ol>
<li>Open <a href="#mods" class="hp-go">Mods</a> and click <span class="chip">New script mod</span>.</li>
<li>Type a name. Use lowercase letters, digits, _ or -. The name is also the folder name, so a name that is already in use is refused.</li>
<li>Type a one-line description, then click <span class="chip">Create mod</span>.</li>
</ol>
<p>PatchWire makes a folder with a <span class="chip">mod.json</span> file, which holds the description and whether the mod is on, and a script named after the mod. The script starts with a commented example. The new mod is on, and it is listed under <span class="chip">Made by you</span> with a <span class="chip">YOUR MOD</span> tag.</p>
<h3>Finding the files</h3>
<p>Select the mod and click <span class="chip">Show in Finder</span>. PatchWire reads every <span class="chip">.reds</span> file in the mod's folder, including files in subfolders, so you can split a mod across several files.</p>
<h3>Editing the script</h3>
<p>Click <span class="chip">Open in editor</span>. PatchWire opens the script in Visual Studio Code when its <span class="chip">code</span> command is on your PATH, and in your default text editor when it is not. To choose one, open <a href="#settings" class="hp-go">Settings</a> and change <span class="chip">Editor for your scripts</span>.</p>
<p>Save the file. Once a build has seen the mod, PatchWire marks it <span class="chip">CHANGED</span> after you edit it, and the strip shows <span class="chip">Your scripts changed. Build to try them.</span> PatchWire watches your mod folders while it runs. It never builds on its own, so click <span class="chip">Build</span> when you want the game to use the change.</p>
<h3>Reading build errors</h3>
<p>When the compiler finds an error in one of your scripts, the build report lists it in one sentence. Click <span class="chip">Details</span> to see the compiler's own lines. Click <span class="chip">Open at line</span> to open the script at that line. The same list is under <span class="chip">Last build errors</span> in <a href="#doctor" class="hp-go">Doctor</a>.</p>
<p>The default text editor cannot go to a line, so it opens the file without one. The line number is shown beside the button.</p>
<h3>Learning the language</h3>
<p>PatchWire doesn't teach redscript. Learn the language from the <a href="https://wiki.redmodding.org/redscript" class="hp-go">redscript documentation</a> on the RED modding wiki.</p>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>A compile error in any enabled mod fails the whole build. Until a build works, the game runs without the mod scripts.</div></div>
`
  },
  {
    id: "when-mods-conflict",
    shard: "14",
    group: "MODS",
    title: "When mods conflict",
    body: `
<p class="hp-lead">Two mods conflict when they change the same part of the game's scripts.</p>
<p>Before every build, PatchWire reads the scripts of the mods that are switched on. It reports conflicts in four places:</p>
<ul>
<li>In the build output, before the compiler runs.</li>
<li>In <a href="#doctor" class="hp-go">Doctor</a>, on the <span class="chip">script conflicts</span> line.</li>
<li>On <a href="#mods" class="hp-go">Mods</a>, as a <span class="chip">CONFLICT</span> tag on the mod's row. Select the mod to see a <span class="chip">Conflicts</span> list with the other mod and the method.</li>
<li>In the terminal, with <span class="chip">patchwire mods conflicts</span>.</li>
</ul>
<h3>What each level means</h3>
<ul>
<li><span class="chip">WARN</span>: two or more mods replace the same method. The build still runs, but only one mod's change takes effect. PatchWire can't tell you which one. The row shows an amber <span class="chip">CONFLICT</span> tag.</li>
<li><span class="chip">INFO</span>: one mod replaces a method and another mod wraps it. The result depends on the order the scripts load in. There is no tag; the note shows in the detail list and in Doctor.</li>
<li><span class="chip">FAIL</span>: two mods define the same method, field, class, struct, enum or function. The build will probably fail. PatchWire still runs the build and names the mods. The row shows a red <span class="chip">CONFLICT</span> tag.</li>
</ul>
<p>Two mods that wrap the same method don't conflict, because wrapped methods run one after another.</p>
<h3>Fixing a conflict</h3>
<ol>
<li>Read the mod names in the message.</li>
<li>On <a href="#mods" class="hp-go">Mods</a>, switch one of them off.</li>
<li>Click <span class="chip">Build</span>.</li>
</ol>
<p>Before you give one up, check both mod pages on Nexus for a compatibility note or a patch that makes the two work together.</p>
<h3>Archive overlaps</h3>
<p>Two archive mods overlap when both replace the same game file. This is often on purpose, for example a patch built on top of another mod, so PatchWire shows no warning tag. It lists the pairs in <a href="#doctor" class="hp-go">Doctor</a> on the <span class="chip">archive overlaps</span> line, in the <span class="chip">Overlaps</span> list of a downloaded mod on <a href="#mods" class="hp-go">Mods</a>, and in the terminal with <span class="chip">patchwire mods overlaps</span>.</p>
<p>Each line gives the two mods, how many files they share and which one probably wins. PatchWire also compares your own archive files in the game's archive folder, and names them "your file". It reads the archives only and changes nothing.</p>
<p>The winner is a prediction. The community guides say the game loads archives in order of file name, capital letters before lowercase, and that the one that loads first wins. Nobody has confirmed that on the Mac game, so treat the winner as a guess. PatchWire shows file counts, not file names, because an archive stores only a hash for each file.</p>
<p>To use the other mod's version, switch off the one that wins. PatchWire can't reorder archives yet.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>A failed build shows each compiler error as a sentence that names the mod and the file. Open <span class="chip">Details</span> under a sentence to see the compiler's own line.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>The check reads script text and knows only the clashes above. It skips mods that are switched off, archive files (see Archive overlaps) and code that a mod guards with an <span class="chip">@if</span> condition. Two mods can still break each other in ways it can't see.</div></div>
`
  },
  {
    id: "save-backups",
    shard: "15",
    group: "KEEPING SAFE",
    title: "Save backups",
    body: `
<p class="hp-lead">PatchWire backs up your saves before every build. You can also back them up yourself and restore any backup.</p>
<h3>Automatic backups</h3>
<p>The <span class="chip">Back up saves before every build</span> switch is on by default. While it's on, every build backs up your saves first, including the build that Launch runs. If your saves haven't changed since the newest backup, PatchWire skips the backup. It keeps the five newest <span class="chip">Before build</span> backups and deletes older ones. If a backup fails, the build stops.</p>
<h3>Backing up now</h3>
<ol>
<li>Open <a href="#saves" class="hp-go">Saves</a>.</li>
<li>Optionally, type a label of up to 60 characters, such as "before the Arasaka heist".</li>
<li>Click <span class="chip">Back up now</span>.</li>
</ol>
<p>PatchWire never deletes manual backups, <span class="chip">Before restore</span> backups or <span class="chip">After game update</span> backups on its own. See <a href="#help/after-a-game-update">After a game update</a>.</p>
<h3>Restoring a backup</h3>
<ol>
<li>Quit Cyberpunk 2077. PatchWire won't restore while the game is running.</li>
<li>On <a href="#saves" class="hp-go">Saves</a>, find the backup and click <span class="chip">Restore</span>, then <span class="chip">Confirm restore</span>.</li>
<li>PatchWire backs up your current saves as a <span class="chip">Before restore</span> backup, then replaces every save in the folder with the saves from the backup you chose.</li>
</ol>
<p><span class="chip">Show in Finder</span> shows the backup file in Finder. <span class="chip">Delete</span> removes a backup permanently.</p>
<h3>Finding a save</h3>
<p>The Your saves section on <a href="#saves" class="hp-go">Saves</a> shows a card for each save in the save folder. A card has the in-game screenshot, the save's name, its kind and time, and its level, street cred, life path, difficulty and play time. If PatchWire can't read a save's details, the card says so. Type a name or quest in the search box, or click a kind to show only those saves.</p>
<h3>Restoring one save</h3>
<ol>
<li>Quit Cyberpunk 2077. PatchWire won't restore while the game is running.</li>
<li>On <a href="#saves" class="hp-go">Saves</a>, find the backup and click <span class="chip">Restore one save&hellip;</span>.</li>
<li>Click the save you want, then click <span class="chip">Confirm restore</span>.</li>
</ol>
<p>Only that save is replaced. If the save is in the folder now, PatchWire first backs up its current copy as a <span class="chip">Before restore</span> backup. To undo the change, open that backup, click <span class="chip">Restore one save&hellip;</span> and pick the same save.</p>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>If Steam Cloud is on, Steam may ask which saves to keep the next time you launch. Choose the local ones.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Restore replaces the whole saves folder, not a single save. To undo a restore, restore the Before restore backup it created.</div></div>
`
  },
  {
    id: "after-a-game-update",
    shard: "16",
    group: "KEEPING SAFE",
    title: "After a game update",
    body: `
<p class="hp-lead">When Steam changes the game's version, PatchWire pauses Build and Launch until you update it for the new version.</p>
<h3>What PatchWire does when it sees an update</h3>
<p>PatchWire compares the game's version with the version recorded with the stock backup. It checks when the app starts, before every build and launch, and in <a href="#doctor" class="hp-go">Doctor</a>. When the versions differ:</p>
<ul>
<li>It backs up your saves, once for each new version. The backup shows as <span class="chip">After game update</span> on <a href="#saves" class="hp-go">Saves</a>, and PatchWire never deletes it on its own.</li>
<li>The strip shows <span class="chip">GAME UPDATED</span>.</li>
<li>Build and Launch stop with the message "Cyberpunk updated to X (was Y). Open Setup to update PatchWire for it."</li>
<li>Doctor shows <span class="chip">Fail</span> on the game version, and Setup gets a <span class="chip">Game update</span> step at the top.</li>
</ul>
<h3>Updating PatchWire for the new version</h3>
<p>The <span class="chip">Game update</span> step in <a href="#setup" class="hp-go">Setup</a> opens by itself. Work through its three parts in order.</p>
<ol>
<li>Click <span class="chip">Check redscript</span>. PatchWire compares your redscript with the versions known to work with this game. Right now it knows one pair: redscript 1.0.2 with game 2.5.0. PatchWire reads your redscript version from the last build log, so it can't tell before your first build. When you're online it also asks GitHub for the newest redscript release, and it shows the release page if there is a newer one. The install button appears only for redscript 1.0.2, the one release PatchWire can check against a checksum.</li>
<li>Click <span class="chip">Refresh stock backup</span>. The stock backup is PatchWire's copy of the game's original scripts, and PatchWire never puts a backup from an older game over a newer one. It looks at the game's script file and picks one of three outcomes:
<ul>
<li>The update replaced the scripts. PatchWire keeps the old backup as <span class="chip">final.redscripts.stock.&lt;old version&gt;</span> in its backups folder and backs up the new scripts. It also moves an old <span class="chip">final.redscripts.bk</span> there, as <span class="chip">final.redscripts.bk.&lt;old version&gt;</span>.</li>
<li>The update left the scripts alone, because the file still holds PatchWire's last build or the old stock. The old backup stays.</li>
<li>Anything else, such as a missing script file, a stock backup that doesn't match its record, or a script file that another tool built. PatchWire changes nothing and says what to check. Verify the game files in Steam, then try again.</li>
</ul></li>
<li>Click <span class="chip">Build now</span>. The build compiles your mods again even if nothing changed. When it succeeds, the update is finished, the strip clears and Build and Launch work again. If it fails, the step stays open.</li>
</ol>
<p>PatchWire has been tested with game 2.5.0 only. For another version, Setup says so, and the steps above still work.</p>
<h3>Playing without mods</h3>
<p><span class="chip">Launch without mods</span> in the Game update step restores the game's original scripts and starts the game through Steam, with no build. It lists what it will do and waits for <span class="chip">Confirm and launch</span>. If the stock backup hasn't been refreshed yet, it does that first.</p>
<h3>In the terminal</h3>
<p><span class="chip">patchwire status</span> shows the update. <span class="chip">patchwire setup game-update</span> runs the same three steps and asks before each one. Add <span class="chip">--yes</span> to answer yes to every question.</p>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Reset and Uninstall refuse to put back a stock backup from an older game version. Refresh the stock backup first.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>A game update can break mods that worked before. If the game crashes after you rebuild, use <a href="#help/doctor-and-fixing-problems">Doctor</a> to find out why.</div></div>
`
  },
  {
    id: "doctor-and-fixing-problems",
    shard: "17",
    group: "KEEPING SAFE",
    title: "Doctor and fixing problems",
    body: `
<p class="hp-lead"><a href="#doctor" class="hp-go">Doctor</a> checks your setup and shows the end of the last build log.</p>
<h3>Status tags</h3>
<ul>
<li><span class="chip">OK</span>: nothing to fix.</li>
<li><span class="chip">Warn</span>: worth checking. A build often clears it.</li>
<li><span class="chip">Fail</span>: something is broken. Builds or the game may not work until you fix it.</li>
<li><span class="chip">Info</span>: a note only.</li>
</ul>
<p>The number next to Doctor in the sidebar counts Warn and Fail results.</p>
<h3>Common results and fixes</h3>
<ul>
<li><strong>game folder, scc, dylib.</strong> The game folder or the redscript compiler is missing. In <a href="#setup" class="hp-go">Setup</a>, use <span class="chip">Find the game</span> or <span class="chip">Install redscript</span>.</li>
<li><strong>quarantine.</strong> macOS has marked the compiler as downloaded from the internet. The result shows a Terminal command that removes the mark. PatchWire never runs it for you.</li>
<li><strong>stock backup.</strong> If the backup is missing, open Setup and click <span class="chip">Build now</span>. If Doctor says the backup doesn't match, don't delete it: PatchWire restores the game's scripts from that copy.</li>
<li><strong>script cache, owned scripts.</strong> The game doesn't match your mods. Click <span class="chip">Build</span>.</li>
<li><strong>old scripts folder.</strong> A leftover from an older version of PatchWire. The next build removes it.</li>
<li><strong>script conflicts.</strong> Two mods that are switched on change the same script code. The result lists them. See <a href="#help/when-mods-conflict">When mods conflict</a>.</li>
<li><strong>archive overlaps.</strong> Two archive mods, or a mod and a file of yours, replace the same game files. This is information. See <a href="#help/when-mods-conflict">When mods conflict</a>.</li>
<li><strong>Files PatchWire did not place.</strong> Warn. It lists the <span class="chip nw">.reds</span> files and the folders that hold them in <span class="chip nw">r6/scripts</span>, and the files in <span class="chip nw">archive/Mac/mod</span> that PatchWire didn't put there. They may be mods you installed by hand. Click <span class="chip">Show in Finder</span> beside one to see it. PatchWire leaves them alone. See <a href="#help/files-you-put-in-yourself">Files you put in yourself</a>.</li>
<li><strong>mod folders.</strong> A mod has a problem and was skipped. The result names the mod and the problem.</li>
<li><strong>game version.</strong> Fail means the game's version differs from the one recorded with the stock backup, usually after a game update. Builds are paused. See <a href="#help/after-a-game-update">After a game update</a>. Otherwise PatchWire has been tested with 2.5.0 only.</li>
<li><strong>free disk space.</strong> The game's disk has less than 2 GB free.</li>
<li><strong>Steam.</strong> Steam isn't running. Start it before you click Launch.</li>
<li><strong>steam launch options.</strong> <span class="chip nw">-skipStartScreen</span> isn't set. This is optional; see the Setup steps.</li>
<li><strong>Save backups.</strong> Warn means you have saves but no backups. Click <span class="chip">Back up now</span> on <a href="#saves" class="hp-go">Saves</a>.</li>
</ul>
<h3>Reading the build log</h3>
<p>Below the checks is the end of the newest build log. Cyan lines are notes, amber lines are warnings and red lines are errors. After a failed build, a <span class="chip">Last build errors</span> list appears above the log. It gives each error as a sentence that names the mod and the file, and <span class="chip">Details</span> under a sentence shows the compiler's own line. Read that list first, then the red lines. <a href="#help/reading-logs">Reading logs</a> covers older build logs, the redscript log and crash reports.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>If the game crashes or misbehaves and you don't know which mod is the cause, click <span class="chip">Find the broken mod</span> on Doctor. See <a href="#help/finding-a-broken-mod">Finding a broken mod</a>. The terminal also has <span class="chip">patchwire doctor</span> with <span class="chip">crash</span> and <span class="chip">safe</span> (builds with every mod off).</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Reset and Uninstall are in the Danger zone at the bottom of Doctor. Read <a href="#help/reset-and-uninstall">Reset and uninstall</a> before you use either.</div></div>
`
  },
  {
    id: "finding-a-broken-mod",
    shard: "18",
    group: "KEEPING SAFE",
    title: "Finding a broken mod",
    body: `
<p class="hp-lead">When the game crashes or misbehaves and you don't know which mod causes it, <span class="chip">Find the broken mod</span> on <a href="#doctor" class="hp-go">Doctor</a> narrows it down.</p>
<p>PatchWire switches off half of your mods and builds. You launch the game, play until you can tell whether the problem is still there, and answer. Each answer removes half of the remaining suspects.</p>
<h3>Before you start</h3>
<ul>
<li>At least 2 mods must be switched on.</li>
<li>No game update can be waiting. If one is, finish the <span class="chip">Game update</span> step in <a href="#setup" class="hp-go">Setup</a> first. See <a href="#help/after-a-game-update">After a game update</a>.</li>
</ul>
<p>The start screen shows how many mods are on and the most rounds the search takes. With 8 mods that is 3 rounds, then one last check with every mod off. PatchWire saves your current mods and settings when you click <span class="chip">Start</span>, and, while the <span class="chip">Back up saves before every build</span> switch on <a href="#saves" class="hp-go">Saves</a> is on, every build backs up your saves first.</p>
<h3>Running a round</h3>
<ol>
<li>PatchWire builds the round. The card shows the round number and the mods that are on.</li>
<li>Click <span class="chip">Launch</span> and play until the problem shows, or until you've played long enough to trust that it won't. Then quit the game.</li>
<li>Click <span class="chip">Still broken</span> if the problem happened, or <span class="chip">Works now</span> if it didn't.</li>
</ol>
<p>If the problem happened, the mod responsible is among the ones that were on. If it didn't, the mod is among the ones that were off. The next round tests half of what is left.</p>
<p>If you can't tell whether the problem happened, click <span class="chip">Can't tell, skip</span>. PatchWire stops without naming a mod and puts your mods back.</p>
<h3>The result</h3>
<p>The card names the mod the problem follows and offers two buttons:</p>
<ul>
<li><span class="chip">Switch the mod off and restore the rest</span> puts back the mods and settings you had when you started, then switches off the mod it named.</li>
<li><span class="chip">Restore everything as it was</span> puts back the mods and settings you had when you started.</li>
</ul>
<p>Neither button builds. Click <span class="chip">Build</span> afterward.</p>
<p>The last round has every mod off. If the problem still happens there, no mod causes it. Try verifying the game files in Steam.</p>
<h3>Stopping and coming back</h3>
<p><span class="chip">Cancel</span> works at any point. It puts your mods and settings back and leaves the build pending.</p>
<p>If you close PatchWire during a search, Doctor shows <span class="chip">A search for a broken mod is in progress</span> when you open it again. Click <span class="chip">Continue</span> to pick up the round, or <span class="chip">Cancel</span>.</p>
<h3>In the terminal</h3>
<p><span class="chip">patchwire doctor bisect</span> runs the same search and shares its progress with the app, so you can start in one and continue in the other. The terminal search ends when one mod is left, without the last check. <span class="chip">patchwire doctor bisect --abort</span> cancels it.</p>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Leave your mods and settings alone during a search. Each round switches mods itself, and restoring puts back what you had when you clicked Start.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>The builds in a search are tests. PatchWire doesn't keep them as your last working build, so <span class="chip">Undo to last working build</span> still goes back to your last real one.</div></div>
`
  },
  {
    id: "reading-logs",
    shard: "19",
    group: "KEEPING SAFE",
    title: "Reading logs",
    body: `
<p class="hp-lead"><a href="#logs" class="hp-go">Logs</a> shows the files to read when a build fails or the game crashes.</p>
<h3>The four tabs</h3>
<ul>
<li><span class="chip">Activity</span> is PatchWire's own record. Each line has the time, what PatchWire did, the result and the files it touched. It is <span class="chip nw">logs/patchwire.log</span> in the PatchWire folder.</li>
<li><span class="chip">Builds</span> lists every build log, newest first. Each build writes one to the <span class="chip nw">logs</span> folder.</li>
<li><span class="chip">redscript</span> is the log the game's redscript compiler writes in the game folder, under <span class="chip nw">r6/logs</span>. <span class="chip nw">redscript_rCURRENT.log</span> is the latest run. Older runs keep a dated name.</li>
<li><span class="chip">Crashes</span> lists the crash reports macOS saved for Cyberpunk 2077, from <span class="chip nw">~/Library/Logs/DiagnosticReports</span>. PatchWire shows the first 200 lines of a report, and above them the app version, the time and the exception when the report has them.</li>
</ul>
<p>If a tab has no files, it says why. The game creates its <span class="chip nw">r6/logs</span> folder the first time it runs with redscript, and macOS only writes a crash report after a crash.</p>
<h3>Reading a log</h3>
<ol>
<li>Pick a tab. When it has several files, click one in the list above the log.</li>
<li>The log shows its last 2,000 lines. If the file is longer, click <span class="chip">Load all</span>.</li>
<li>Type in the filter box to show only lines that contain your text. <span class="chip">Errors only</span> and <span class="chip">Warnings only</span> show lines that start with <span class="chip nw">[ERROR</span> or <span class="chip nw">[WARN</span>. Turn on both to see both kinds.</li>
</ol>
<p>Lines that start with <span class="chip nw">[INFO</span>, <span class="chip nw">[WARN</span> or <span class="chip nw">[ERROR</span> are cyan, amber and red, as in Doctor. Other lines have no colour, so the two toggles find nothing in Activity or Crashes. The filter box works on every tab, and only searches the lines that are loaded.</p>
<p>The screen reads the files when you open it and when you click <span class="chip">Refresh</span>. It doesn't update while you watch.</p>
<h3>Sharing a log</h3>
<p><span class="chip">Copy</span> copies the lines the log is showing, or only the matching lines if you filtered. <span class="chip">Show in Finder</span> shows the file itself.</p>
<h3>Saving a support bundle</h3>
<p>On Crashes, click <span class="chip">Save a support bundle</span>. PatchWire writes a folder to <span class="chip nw">reports</span> in the PatchWire folder, and shows it in Finder. It is the same bundle as <span class="chip">patchwire doctor crash</span>. Attach it when you ask for help.</p>
<p>The bundle holds:</p>
<ul>
<li>a summary, with the game version and the top frames of each crash report;</li>
<li>the crash reports since your last launch, or from the last 24 hours if PatchWire hasn't recorded a launch;</li>
<li>the game's log lines from macOS for that period (up to 2,000);</li>
<li>the game's <span class="chip nw">.log</span> files that changed in that period, including the redscript log;</li>
<li>the last build log, the Doctor results, the list of mods with their checksums, and PatchWire's state file.</li>
</ul>
<p>It never includes your saves.</p>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Logs contain file paths, and those paths include your Mac username. Read the bundle's <span class="chip nw">summary.md</span> before you post it in public.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>In Terminal, <span class="chip">patchwire logs</span> lists the files, and <span class="chip">patchwire logs builds --lines 100</span> prints the end of the newest build log. <span class="chip">--file</span> picks another file, and <span class="chip">--lines 0</span> prints all of it.</div></div>
`
  },
  {
    id: "reset-and-uninstall",
    shard: "20",
    group: "KEEPING SAFE",
    title: "Reset and uninstall",
    body: `
<p class="hp-lead">Reset to stock and Uninstall are in the Danger zone at the bottom of <a href="#doctor" class="hp-go">Doctor</a>. Both ask you to confirm.</p>
<h3>Resetting to stock</h3>
<p>Click <span class="chip">Reset to stock</span>. PatchWire lists what it will do, then waits for you to click <span class="chip">Confirm reset</span>. The button disappears after 5 seconds if you don't click it.</p>
<p><strong>Reset removes:</strong></p>
<ul>
<li>The mod-built scripts in the game. PatchWire puts back the originals from the stock backup. After a game update it refuses until the stock backup is refreshed.</li>
<li>The <span class="chip">patchwire</span> folder in the game's <span class="chip">r6/scripts</span> folder.</li>
<li>The <span class="chip">final.redscripts.bk</span> file.</li>
<li>The archive files that PatchWire placed in the game. Other archive files stay.</li>
<li>Leftovers from older versions of PatchWire, if any.</li>
</ul>
<p><strong>Reset keeps</strong> your mods and their settings, your downloaded mods, the compiler files (scc), the stock backup, files you added yourself, your saves and your save backups. To put your mods back in the game, build again.</p>
<div class="hp-call danger"><span class="hp-ctag">DANGER</span><div>After a reset, no mods are in the game until you build again.</div></div>
<h3>Uninstalling</h3>
<p>Type <span class="chip">uninstall</span> in the box to unlock <span class="chip">Uninstall</span>. Uninstall does everything Reset does, and also deletes:</p>
<ul>
<li>The redscript compiler files (scc and libscc_lib.dylib).</li>
<li>The stock backup of the game's scripts, after restoring the scripts from it.</li>
<li>PatchWire's build record and its saved choices: the game folder, your mods folder and the save backup switch.</li>
<li>The downloaded redscript in PatchWire's staging folder.</li>
</ul>
<p><strong>Uninstall keeps</strong> your mods and their settings, your downloaded mods, your logs and reports, the files in your mods folder, your saves and your save backups. It doesn't change Steam, so remove <span class="chip nw">-skipStartScreen</span> from the Launch Options yourself if you added it. The PatchWire app stays on your Mac.</p>
<p>Uninstall won't run while the game is running. When it finishes, close and reopen PatchWire. To use PatchWire again, work through Setup. The first build backs up the game's original scripts again.</p>
<div class="hp-call danger"><span class="hp-ctag">DANGER</span><div>Uninstall deletes the stock backup and the compiler, and you can't undo it. Setup can install everything again, but it needs an internet connection to download redscript.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>To stop using mods without deleting anything, switch them off on Mods and build.</div></div>
`
  }
];

if (typeof module !== "undefined") module.exports = HELP_PAGES;
