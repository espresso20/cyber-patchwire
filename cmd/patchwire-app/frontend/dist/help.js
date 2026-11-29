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
<p class="hp-lead">PatchWire installs, tunes and removes Cyberpunk 2077 mods on the Mac, and leaves the game itself alone.</p>
<p>It handles redscript mods and archive mods (<span class="chip">.archive</span> files). A handful ship with the app, and you can add more from Nexus. It never modifies the game's program file (<span class="chip">Cyberpunk2077.app</span>) or your Steam settings, and you still start the game through Steam. To take everything back out, see <a href="#help/reset-and-uninstall">Reset and uninstall</a>.</p>
<h3>First run</h3>
<p>Open <a href="#setup" class="hp-go">Setup</a> and go down the list. A step marked <span class="chip">Needed</span> or <span class="chip">Blocked</span> opens up to show what to click.</p>
<ol>
<li><strong>Game found.</strong> Click <span class="chip">Find the game</span>, then <span class="chip">Use this folder</span>. If nothing turns up, click <span class="chip">Choose a folder</span> and pick the Cyberpunk 2077 folder.</li>
<li><strong>Game version.</strong> PatchWire is tested on 2.5.0. Any other version shows Needed. Mods may still work there, but nobody has checked.</li>
<li><strong>redscript compiler.</strong> Click <span class="chip">Install redscript</span>. You see what it will download, and nothing downloads until you click <span class="chip">Download and install</span>.</li>
<li><strong>Stock script backup.</strong> Click <span class="chip">Build now</span>. The first build copies the game's original scripts, so they can always be put back.</li>
<li><strong>Skip the 'press any key' screen.</strong> Optional. Click <span class="chip">Copy</span> and paste <span class="chip nw">-skipStartScreen</span> into the game's Launch Options in Steam. PatchWire won't edit Steam for you.</li>
<li><strong>Choose your mods.</strong> Always Done. It lists the mods that are switched on. Change them on <a href="#mods" class="hp-go">Mods</a>.</li>
<li><strong>Mods built.</strong> Click <span class="chip">Build now</span> once your mods are set.</li>
</ol>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>The number next to Setup in the sidebar is how many steps are left.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Installing redscript needs the internet (it downloads from GitHub). Everything else works offline.</div></div>
`
  },
  {
    id: "build-then-launch",
    shard: "02",
    group: "START HERE",
    title: "Build, then launch",
    body: `
<p class="hp-lead">Your changes reach the game only when you build.</p>
<p>A build compiles your switched-on mods and copies them into the game. That covers every switch you flipped, slider you moved, and mod you installed, updated or removed since the last one.</p>
<ol>
<li>Make your changes on <a href="#mods" class="hp-go">Mods</a>.</li>
<li><span class="chip">BUILD PENDING</span> in the strip at the top means the game is behind your changes.</li>
<li>Click <span class="chip">Build</span>. If nothing changed, PatchWire says so and skips it.</li>
<li>Click <span class="chip">Launch</span> to start the game.</li>
</ol>
<p><span class="chip">Launch</span> runs the build for you if anything changed, then starts the game through Steam, so you can skip Build. If that build fails, the game doesn't start. The <span class="chip">Build</span> box in the strip reads <span class="chip">OK</span> after a good build, <span class="chip">FAILED</span> after a bad one and <span class="chip">NONE</span> before your first.</p>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>If a build fails, open <a href="#doctor" class="hp-go">Doctor</a> and start with the red lines in the last build log. <a href="#help/doctor-and-fixing-problems">Doctor and fixing problems</a> covers the rest.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Your saves are backed up before every build. See <a href="#help/save-backups">Save backups</a>.</div></div>
`
  },
  {
    id: "tuning-the-built-in-chrome",
    shard: "03",
    group: "MODS",
    title: "Tuning the built-in chrome",
    body: `
<p class="hp-lead">The mods that ship with PatchWire all have dials. Here's how to turn them.</p>
<ol>
<li>Open <a href="#mods" class="hp-go">Mods</a>. Every mod in the <span class="chip">Installed</span> list has a switch. Switching one off keeps its values for next time.</li>
<li>Click a mod's name to open its settings. Drag a slider, or flip the switch on a yes/no setting. The big number is the current value. The yellow tick on the slider is the default.</li>
<li>Some settings have <span class="chip">In game</span> lines underneath that turn the number into something you'll notice while playing. The tag beside them, such as <span class="chip">NORMAL</span> or <span class="chip">STRONG</span>, says how hard you're pushing it.</li>
<li><span class="chip">Reset to default</span> puts that one setting back. The button shows what the default is.</li>
<li>Click <span class="chip">Build</span> to apply.</li>
</ol>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Nothing changes in the game until you build. Until then the strip shows <span class="chip">BUILD PENDING</span>.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Your values live in PatchWire's own settings file. The mod files themselves are never edited.</div></div>
`
  },
  {
    id: "adding-mods-from-nexus",
    shard: "04",
    group: "MODS",
    title: "Adding mods from Nexus",
    body: `
<p class="hp-lead">You download from Nexus. PatchWire checks the file and installs it if it can run on the Mac.</p>
<ol>
<li><strong>Pick a mods folder.</strong> On <a href="#mods" class="hp-go">Mods</a> click <span class="chip">Add mods</span>. The first time, it asks where you keep downloaded mods. Click <span class="chip">Create Downloads › Cyberpunk Mods</span> for a new folder, or <span class="chip">Choose a folder</span> to use one you have. PatchWire only looks there.</li>
<li><strong>Download.</strong> On the mod's Nexus page, click <span class="chip">Manual Download</span> and save the file into that folder. <span class="chip">.zip</span>, <span class="chip">.7z</span> and <span class="chip">.rar</span> all work.</li>
<li><strong>Check.</strong> Click <span class="chip">Add mods</span> again, or <span class="chip">Look again</span> if the panel is open. Each file gets a card with either <span class="chip">Install</span> or <span class="chip">Can't install</span> and the reason. <span class="chip">What's inside</span> lists the files.</li>
<li><strong>Install.</strong> Click <span class="chip">Install</span>. The mod shows up under <span class="chip">Downloaded</span> in the Mods list.</li>
<li><strong>Build.</strong> Click <span class="chip">Build now</span> in the green message, or use Build or Launch in the strip.</li>
</ol>
<h3>Drag and drop</h3>
<p>Or drag a mod file from anywhere on your Mac onto the PatchWire window. It gets checked on the spot, and its card shows up under <span class="chip">Dropped</span>.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Keep Cyberpunk mods in a folder of their own. If you point PatchWire at your main Downloads folder, it only lists files named the way Nexus names them.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Installing doesn't touch the game; the mod goes in at the next build. For why a card says Can't install, see <a href="#help/what-works-on-mac">What works on Mac</a>.</div></div>
`
  },
  {
    id: "what-works-on-mac",
    shard: "05",
    group: "MODS",
    title: "What works on Mac",
    body: `
<p class="hp-lead">Most PC mod frameworks work by injecting code into the game. The Mac version can't load them, so PatchWire installs only the kinds of mod that need nothing extra.</p>
<h3>These install</h3>
<ul>
<li><strong>Redscript mods.</strong> Script files (<span class="chip">.reds</span>) that PatchWire compiles into the game.</li>
<li><strong>Archive mods.</strong> <span class="chip">.archive</span> files, copied into the game's <span class="chip">archive/Mac/mod</span> folder. Tested in game on 2.5.0.</li>
<li>A download with both kinds installs too. Its card says <span class="chip">mixed</span>.</li>
</ul>
<h3>These are refused, and why</h3>
<p><strong>Cyber Engine Tweaks.</strong> A Windows add-on that hooks into the running game. Its mods are Lua scripts (<span class="chip">.lua</span>).</p>
<p><strong>RED4ext.</strong> A Windows plugin loader. Anything with Windows plugins (<span class="chip">.dll</span>) or a <span class="chip">red4ext</span> folder needs it.</p>
<p><strong>ArchiveXL.</strong> Built on those Windows plugins. Its mods include <span class="chip">.xl</span> files.</p>
<p><strong>TweakXL.</strong> Also built on them. Its mods include tweak files (<span class="chip">.yaml</span>, <span class="chip">.yml</span> or <span class="chip">.tweak</span>, or an <span class="chip">r6/tweaks</span> folder).</p>
<p><strong>Codeware.</strong> A library other script mods build on. It doesn't exist on the Mac. PatchWire reads each script without running it and refuses any that call Codeware.</p>
<p><strong>Mod Settings.</strong> An in-game settings menu, also missing on the Mac. Caught the same way as Codeware.</p>
<p><strong>REDmod.</strong> The PC game's own mod format, recognisable by a <span class="chip">mods/name/info.json</span> file. The Mac game doesn't support it.</p>
<p><strong>Programs.</strong> Files such as <span class="chip">.exe</span>, <span class="chip">.asi</span>, <span class="chip">.dylib</span>, <span class="chip">.so</span> or an app bundle. PatchWire never installs programs.</p>
<p><strong>Anything else.</strong> A download is also refused if it has files PatchWire doesn't recognise, has no usable scripts or archives, unpacks to over 200 MB or over 5,000 files, or is unsafe to unpack (links, or paths that climb out of the folder). Files that aren't Cyberpunk mods at all go under <span class="chip">Not Cyberpunk mods</span>.</p>
<h3>Spotting a Mac-friendly mod</h3>
<p>Check the <span class="chip">Requirements</span> tab on the mod's Nexus page. If it needs only redscript, or nothing, it's usually fine. If it lists Cyber Engine Tweaks, RED4ext, ArchiveXL, TweakXL, Codeware or Mod Settings, skip it. redscript itself is fine: Setup installs it.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Requirements is a quick filter, not a guarantee. PatchWire's check of the actual file decides, and checking never runs anything inside it.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>There is no override for Can't install. A refused mod would not run on the Mac game.</div></div>
`
  },
  {
    id: "updating-and-removing-mods",
    shard: "06",
    group: "MODS",
    title: "Updating and removing mods",
    body: `
<p class="hp-lead">To update a mod, download the new file. To remove one, it's two clicks and a build.</p>
<h3>Update a mod</h3>
<ol>
<li>On the mod's Nexus page, click <span class="chip">Manual Download</span> for the new version and save it into your mods folder.</li>
<li>On <a href="#mods" class="hp-go">Mods</a> click <span class="chip">Add mods</span>. The new file's card shows <span class="chip">Update</span> and the version it replaces.</li>
<li>Click <span class="chip">Update</span>. The mod stays switched on or off, as it was.</li>
<li>Click <span class="chip">Build now</span>.</li>
</ol>
<p>PatchWire matches versions by the Nexus mod number in the file name. Rename the file and it looks like a different mod. A card that says <span class="chip">Installed</span> means you already have that exact file.</p>
<h3>Remove a mod</h3>
<ol>
<li>On <a href="#mods" class="hp-go">Mods</a>, click the mod under <span class="chip">Downloaded</span>.</li>
<li>Click <span class="chip">Remove</span>, then <span class="chip">Confirm remove</span>. The confirm button disappears after 5 seconds.</li>
<li>Click <span class="chip">Build now</span> to take it out of the game.</li>
</ol>
<p>Remove deletes PatchWire's copy of the mod. The file you downloaded stays in your mods folder.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>To stop using a mod for a while, switch it off instead. It stays installed.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>The mods that ship with PatchWire can be switched off but not removed.</div></div>
`
  },
  {
    id: "files-you-put-in-yourself",
    shard: "07",
    group: "MODS",
    title: "Files you put in yourself",
    body: `
<p class="hp-lead">If you copy files into the game folder yourself, PatchWire leaves them alone.</p>
<h3>Not managed by PatchWire</h3>
<p>On <a href="#doctor" class="hp-go">Doctor</a>, <span class="chip">Not managed by PatchWire</span> names an <span class="chip">.archive</span> file in the game's <span class="chip">archive/Mac/mod</span> folder that PatchWire didn't put there. PatchWire only deletes archive files it placed itself, so yours survive builds, Remove, Reset and Uninstall.</p>
<p><span class="chip">foreign scripts</span> is the same idea for scripts: files in the game's <span class="chip">r6/scripts</span> folder outside the <span class="chip">patchwire</span> folder. PatchWire lists them and doesn't touch them.</p>
<h3>Name clashes</h3>
<ol>
<li>If a download has an archive with the same name as one of yours, PatchWire refuses to install it and names the file it clashes with. Capital letters don't count, so <span class="chip">Mod.archive</span> and <span class="chip">mod.archive</span> clash.</li>
<li>If a clash turns up later, the build skips that archive and tells you. Your file stays.</li>
<li>To fix it, rename or move your own file in Finder, then install or build again.</li>
</ol>
<p>Two mods that would write the same file also clash. PatchWire refuses the second and names the first.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Not managed is a note, not a warning. Doctor lists those files so you know they're there.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>PatchWire doesn't check whether files you added yourself work with the game or with your other mods.</div></div>
`
  },
  {
    id: "save-backups",
    shard: "08",
    group: "KEEPING SAFE",
    title: "Save backups",
    body: `
<p class="hp-lead">PatchWire copies your saves before it changes anything.</p>
<h3>Automatic</h3>
<p>Every build backs up your saves first, including the build Launch does for you. The switch for this, <span class="chip">Back up saves before every build</span>, is on from the start. If your saves haven't changed since the newest backup, it skips the copy. PatchWire keeps the five newest <span class="chip">Before build</span> backups and deletes older ones. If a backup fails, the build stops.</p>
<h3>Back up now</h3>
<ol>
<li>Open <a href="#saves" class="hp-go">Saves</a>.</li>
<li>Add a label if you like (up to 60 characters), such as "before the Arasaka heist".</li>
<li>Click <span class="chip">Back up now</span>.</li>
</ol>
<p>Manual backups and <span class="chip">Before restore</span> backups are never deleted automatically.</p>
<h3>Restoring</h3>
<ol>
<li>Quit Cyberpunk 2077. PatchWire won't restore while the game is running.</li>
<li>On <a href="#saves" class="hp-go">Saves</a>, find the backup and click <span class="chip">Restore</span>, then <span class="chip">Confirm restore</span>.</li>
<li>PatchWire backs up your current saves as a <span class="chip">Before restore</span> backup, then replaces every save in the folder with the ones from the backup you picked.</li>
</ol>
<p><span class="chip">Show in Finder</span> shows the backup file in Finder. <span class="chip">Delete</span> removes a backup from your disk for good.</p>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>If Steam Cloud is on, Steam may ask which saves to keep the next time you launch. Choose the local ones.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Restore swaps the whole saves folder, not one save. If you change your mind, restore the Before restore backup.</div></div>
`
  },
  {
    id: "doctor-and-fixing-problems",
    shard: "09",
    group: "KEEPING SAFE",
    title: "Doctor and fixing problems",
    body: `
<p class="hp-lead">When the chrome glitches, see the ripperdoc. <a href="#doctor" class="hp-go">Doctor</a> runs health checks and shows the end of the last build log.</p>
<h3>What the status tags mean</h3>
<ul>
<li><span class="chip">OK</span>: nothing to do.</li>
<li><span class="chip">Warn</span>: worth a look. A build often clears it.</li>
<li><span class="chip">Fail</span>: something is broken. Builds or the game may not work until it's fixed.</li>
<li><span class="chip">Info</span>: a note, nothing more. The number next to Doctor in the sidebar counts Warn and Fail.</li>
</ul>
<h3>Common lines and what to do</h3>
<ul>
<li><strong>game folder, scc, dylib.</strong> The game folder or the redscript compiler is missing. In <a href="#setup" class="hp-go">Setup</a>, use <span class="chip">Find the game</span> or <span class="chip">Install redscript</span>.</li>
<li><strong>quarantine.</strong> macOS has flagged the compiler as downloaded from the internet. The line shows a Terminal command that clears the flag. PatchWire never runs it for you.</li>
<li><strong>stock backup.</strong> If it's missing, open Setup and click <span class="chip">Build now</span>. If it says the backup doesn't match, leave it alone: PatchWire restores the game's scripts from that copy.</li>
<li><strong>script cache, owned scripts.</strong> The game doesn't match your mods. Click <span class="chip">Build</span>.</li>
<li><strong>old scripts folder.</strong> Left over from an older PatchWire. The next build removes it.</li>
<li><strong>foreign scripts, archive files.</strong> Files you added yourself. See <a href="#help/files-you-put-in-yourself">Files you put in yourself</a>.</li>
<li><strong>mod folders.</strong> A mod has a problem and was skipped. The line says which and why.</li>
<li><strong>game version.</strong> The game's version differs from the one recorded with the stock backup, usually after a game update. Only 2.5.0 is tested.</li>
<li><strong>free disk space.</strong> Less than 2 GB free on the game's disk.</li>
<li><strong>Steam.</strong> Steam isn't running. Start it before Launch.</li>
<li><strong>steam launch options.</strong> <span class="chip nw">-skipStartScreen</span> isn't set. It's optional; see the Setup steps.</li>
<li><strong>Save backups.</strong> A Warn means you have saves but no backup. Click <span class="chip">Back up now</span> on <a href="#saves" class="hp-go">Saves</a>.</li>
</ul>
<h3>Last build log</h3>
<p>Under the checks is the end of the newest build log. Cyan lines are notes, amber are warnings, red are errors. After a failed build, read the red first.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>The terminal version of PatchWire has more Doctor tools: <span class="chip">patchwire doctor</span> with <span class="chip">crash</span>, <span class="chip">safe</span> (builds with every mod off) and <span class="chip">bisect</span> (narrows down which mod causes a problem).</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Reset and Uninstall sit in the Danger zone at the bottom of Doctor. Read <a href="#help/reset-and-uninstall">Reset and uninstall</a> before pressing either.</div></div>
`
  },
  {
    id: "reset-and-uninstall",
    shard: "10",
    group: "KEEPING SAFE",
    title: "Reset and uninstall",
    body: `
<p class="hp-lead">Both are in the Danger zone at the bottom of <a href="#doctor" class="hp-go">Doctor</a>, and both make you confirm first.</p>
<h3>Reset to stock</h3>
<p>Click <span class="chip">Reset to stock</span>. It lists exactly what it will do, then waits for <span class="chip">Confirm reset</span>. If you do nothing, the button disappears after 5 seconds.</p>
<p><strong>It removes:</strong></p>
<ul>
<li>The mod-built scripts in the game, replaced by the originals from the stock backup.</li>
<li>The <span class="chip">patchwire</span> folder in the game's <span class="chip">r6/scripts</span> folder.</li>
<li>The <span class="chip">final.redscripts.bk</span> file.</li>
<li>The archive files PatchWire placed in the game, and no others.</li>
<li>Leftovers from older versions of PatchWire, if there are any.</li>
</ul>
<p><strong>It keeps:</strong> your mods and their settings, your downloaded mods, the compiler files (scc), the stock backup, files you added yourself, your saves and your save backups. Build again to put your mods back.</p>
<div class="hp-call danger"><span class="hp-ctag">DANGER</span><div>Reset takes every mod out of the game until you build again.</div></div>
<h3>Uninstall everything</h3>
<p>Type <span class="chip">uninstall</span> in the box to unlock <span class="chip">Uninstall</span>. It does everything Reset does, and also deletes:</p>
<ul>
<li>The redscript compiler files (scc and libscc_lib.dylib).</li>
<li>The stock backup of the game's scripts, after restoring from it.</li>
<li>PatchWire's build record and its saved choices (the game folder, your mods folder and the save backup switch).</li>
<li>The downloaded redscript in PatchWire's staging folder.</li>
</ul>
<p><strong>It keeps:</strong> your mods and their settings, your downloaded mods, your logs and reports, the files in your mods folder, your saves and your save backups. It doesn't touch Steam, so remove <span class="chip nw">-skipStartScreen</span> from the Launch Options yourself if you want it gone. The PatchWire app itself stays.</p>
<p>Uninstall won't run while the game is running. When it finishes, close and reopen PatchWire. To use it again, go through Setup; the first build backs up the game's original scripts again.</p>
<div class="hp-call danger"><span class="hp-ctag">DANGER</span><div>Uninstall deletes the stock backup and the compiler. There is no undo. Setup can set it all up again, but it needs the internet to download redscript.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>If you only want a break from mods, switch them off on Mods and build. Nothing gets deleted.</div></div>
`
  }
];

if (typeof module !== "undefined") module.exports = HELP_PAGES;
