/* PatchWire field guide: the Help pages as data.
 *
 * One array of { id, shard, group, title, body }. body is a small HTML string:
 *   <p>, <ol>, <ul>, <li>, <strong>, <span class="chip"> for a name on screen,
 *   <a href="#saves"> to open a screen, <a href="#help/<id>"> to open a page,
 *   <div class="hp-call tip|warn|danger"><span class="hp-ctag">TAG</span><div>text</div></div>.
 * Nothing here is fetched and nothing runs, so the same text can be exported to a wiki.
 * Every statement is checked against the code; see the accuracy notes in the commit message.
 */
const HELP_PAGES = [
  {
    id: "jacking-in",
    shard: "01",
    group: "START HERE",
    title: "Jacking in",
    body: `
<p class="hp-lead">PatchWire is a mod manager for Cyberpunk 2077 on the Mac. It slots mods into the game, and it can take every one of them out again.</p>
<p>What it does: it adds script mods (redscript) and archive mods (<span class="chip">.archive</span> files) to your game folder. A few mods come inside the app. You can add more from Nexus.</p>
<p>What it never does: it never changes the game's program file (<span class="chip">Cyberpunk2077.app</span>), and it never changes your Steam settings. The game starts through Steam, as usual. Everything PatchWire adds can be removed, see <a href="#help/reset-and-uninstall">Reset and uninstall</a>.</p>
<h3>First run</h3>
<p>Open <a href="#setup" class="hp-go">Setup</a> and work down the list. A step marked <span class="chip">Needed</span> or <span class="chip">Blocked</span> opens to show a button.</p>
<ol>
<li><strong>Game found.</strong> Click <span class="chip">Find the game</span>, then <span class="chip">Use this folder</span>. If it finds nothing, click <span class="chip">Choose a folder</span> and pick the Cyberpunk 2077 folder yourself.</li>
<li><strong>Game version.</strong> Only game version 2.5.0 has been tested. Another version shows Needed, and the mods may still work.</li>
<li><strong>redscript compiler.</strong> Click <span class="chip">Install redscript</span>. PatchWire tells you what it will download, and downloads only after you click <span class="chip">Download and install</span>.</li>
<li><strong>Stock script backup.</strong> Click <span class="chip">Build now</span>. The first build saves a copy of the game's original scripts before it changes anything.</li>
<li><strong>Skip the 'press any key' screen.</strong> Optional. Click <span class="chip">Copy</span>, then paste <span class="chip nw">-skipStartScreen</span> into the game's Launch Options in Steam. PatchWire only shows you how; you make the change in Steam yourself.</li>
<li><strong>Choose your mods.</strong> Always shows Done. It lists which mods are on. Change them on <a href="#mods" class="hp-go">Mods</a>.</li>
<li><strong>Mods built.</strong> Click <span class="chip">Build now</span> once your mods are chosen.</li>
</ol>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>The number on the Setup tab in the sidebar is how many steps are not done yet.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Installing redscript is the one thing that needs the internet. It downloads from GitHub. The rest of the app works offline.</div></div>
`
  },
  {
    id: "build-then-launch",
    shard: "02",
    group: "START HERE",
    title: "Build, then launch",
    body: `
<p class="hp-lead">Mods are not in the game until you build. Think of Build as flashing the chrome you picked.</p>
<p>A build compiles your switched-on mods and puts them in the game. Turning a mod on or off, moving a slider, installing, updating or removing a mod changes nothing in the game until the next build.</p>
<ol>
<li>Make your changes on <a href="#mods" class="hp-go">Mods</a>.</li>
<li>Look at the strip at the top. <span class="chip">BUILD PENDING</span> means what is in the game no longer matches your choices.</li>
<li>Click <span class="chip">Build</span>. If nothing changed, PatchWire says so and does nothing.</li>
<li>Click <span class="chip">Launch</span> to start the game.</li>
</ol>
<p><span class="chip">Launch</span> builds first when something changed, then opens the game through Steam. If that build fails, the game does not start.</p>
<p>The <span class="chip">Build</span> box in the strip says <span class="chip">OK</span> after a good build, <span class="chip">FAILED</span> after a bad one, and <span class="chip">NONE</span> if you have never built.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>You can skip Build and just press Launch. It does the build for you.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>If a build fails, open <a href="#doctor" class="hp-go">Doctor</a> and read the red lines in the last build log. <a href="#help/doctor-and-fixing-problems">Doctor and fixing problems</a> explains the rest.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Before each build PatchWire backs up your saves. See <a href="#help/save-backups">Save backups</a>.</div></div>
`
  },
  {
    id: "tuning-the-built-in-chrome",
    shard: "03",
    group: "MODS",
    title: "Tuning the built-in chrome",
    body: `
<p class="hp-lead">The mods that ship inside PatchWire are your starter chrome. Turn them on, then tune them to taste.</p>
<ol>
<li>Open <a href="#mods" class="hp-go">Mods</a>. The <span class="chip">Installed</span> list shows every mod with a switch.</li>
<li>Flip a mod's switch to turn it on or off. A mod that is off keeps its values for when you turn it back on.</li>
<li>Click a mod's name to open its settings on the right.</li>
<li>Drag a slider, or flip the switch on a yes/no setting. The big number is the value. The yellow tick on the slider marks the default.</li>
<li>Read the <span class="chip">In game</span> lines under a setting, where there are any. They say what that value means in play. A tag such as <span class="chip">NORMAL</span> or <span class="chip">STRONG</span> gives the feel at a glance.</li>
<li>Click <span class="chip">Reset to default</span> to put one setting back. The button shows the default value.</li>
<li>Click <span class="chip">Build</span> to apply it.</li>
</ol>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Nothing changes in the game until you build. The strip shows <span class="chip">BUILD PENDING</span> in the meantime.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Your values are saved in PatchWire's own settings file. The mods themselves are never edited. The bundled mods can be switched off but not removed.</div></div>
`
  },
  {
    id: "adding-mods-from-nexus",
    shard: "04",
    group: "MODS",
    title: "Adding mods from Nexus",
    body: `
<p class="hp-lead">The black market runs through Nexus Mods. You download the file, PatchWire checks it and slots it in.</p>
<ol>
<li><strong>Choose a mods folder.</strong> On <a href="#mods" class="hp-go">Mods</a> click <span class="chip">Add mods</span>. The first time, PatchWire asks where you keep downloaded mods. Click <span class="chip">Create Downloads › Cyberpunk Mods</span> to make a folder, or <span class="chip">Choose a folder</span> to pick one. PatchWire only looks in that folder.</li>
<li><strong>Download.</strong> On the mod's Nexus page click <span class="chip">Manual Download</span> and save the file into that folder. PatchWire reads <span class="chip">.zip</span>, <span class="chip">.7z</span> and <span class="chip">.rar</span> files.</li>
<li><strong>Look.</strong> Back in PatchWire click <span class="chip">Add mods</span>, or <span class="chip">Look again</span> if the panel is already open. Each file gets a card. It says <span class="chip">Install</span>, or <span class="chip">Can't install</span> with the reasons. <span class="chip">What's inside</span> lists the files.</li>
<li><strong>Install.</strong> Click <span class="chip">Install</span>. The mod appears under <span class="chip">Downloaded</span> in the Mods list.</li>
<li><strong>Build.</strong> Click <span class="chip">Build now</span> in the green message, or use Build or Launch in the strip.</li>
</ol>
<h3>Drag and drop</h3>
<p>You can also drop a mod file onto the PatchWire window. PatchWire checks it right away and shows its card under <span class="chip">Dropped</span>. The file can be anywhere on your Mac.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Give Cyberpunk mods a folder of their own. If you choose your main Downloads folder, PatchWire lists only files named the way Nexus names them.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Install does not touch the game. The mod goes into the game at the next build. If a card says Can't install, <a href="#help/what-works-on-mac">here is why</a>.</div></div>
`
  },
  {
    id: "what-works-on-mac",
    shard: "05",
    group: "MODS",
    title: "What works on Mac",
    body: `
<p class="hp-lead">The Mac game is not the PC game. Anything that has to inject code into the game cannot load here.</p>
<h3>These install</h3>
<ul>
<li><strong>Redscript mods.</strong> Script files (<span class="chip">.reds</span>) that PatchWire compiles into the game.</li>
<li><strong>Archive mods.</strong> <span class="chip">.archive</span> files. PatchWire copies them into the game's <span class="chip">archive/Mac/mod</span> folder. Tested in the game on version 2.5.0.</li>
<li>A download with both kinds installs too. The card calls it <span class="chip">mixed</span>.</li>
</ul>
<h3>These are refused, and why</h3>
<p><strong>Cyber Engine Tweaks.</strong> A Windows program that attaches to the game. There is no way to load it on the Mac game. Mods that run on it ship Lua scripts (<span class="chip">.lua</span>), and PatchWire refuses them.</p>
<p><strong>RED4ext.</strong> A Windows plugin loader. Mods that ship Windows plugins (<span class="chip">.dll</span>) or a <span class="chip">red4ext</span> folder cannot run on the Mac game.</p>
<p><strong>ArchiveXL.</strong> A framework that depends on those Windows plugins. Its mods ship <span class="chip">.xl</span> files and are refused.</p>
<p><strong>TweakXL.</strong> Another framework that depends on them. Its mods ship tweak files (<span class="chip">.yaml</span>, <span class="chip">.yml</span> or <span class="chip">.tweak</span>, or an <span class="chip">r6/tweaks</span> folder) and are refused.</p>
<p><strong>Codeware.</strong> A library other scripts build on. It is not available on the Mac game. PatchWire reads the script files without running them, and refuses a mod whose scripts need it.</p>
<p><strong>Mod Settings.</strong> A settings menu inside the game. It is not available on the Mac game. PatchWire refuses a mod whose scripts need it, the same way as Codeware.</p>
<p><strong>REDmod.</strong> The PC game's own mod format, with a <span class="chip">mods/name/info.json</span> file. The Mac game does not have it.</p>
<p><strong>Programs.</strong> Files such as <span class="chip">.exe</span>, <span class="chip">.asi</span>, <span class="chip">.dylib</span>, <span class="chip">.so</span> or an app bundle. PatchWire copies script and archive files only, and never installs programs.</p>
<p><strong>Anything else.</strong> A download is also refused if it holds files PatchWire does not recognise, if it has no scripts or archives it can use, if it unpacks to more than 200 MB or holds more than 5,000 files, or if it is unsafe to unpack (links, or paths that climb out of the folder). A file that is not a Cyberpunk mod at all sits under <span class="chip">Not Cyberpunk mods</span>.</p>
<h3>Spotting a Mac-friendly mod</h3>
<p>On the mod's Nexus page, open the <span class="chip">Requirements</span> tab. A mod that needs only redscript, or nothing, is usually fine. Skip a mod that lists Cyber Engine Tweaks, RED4ext, ArchiveXL, TweakXL, Codeware or Mod Settings. PatchWire does not need redscript listed: Setup installs it for you.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>The Requirements tab is a quick filter. PatchWire's own check of the file is the final word, and it opens the file without running anything.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>There is no override for Can't install. If PatchWire refuses a mod, it would not run on the Mac game.</div></div>
`
  },
  {
    id: "updating-and-removing-mods",
    shard: "06",
    group: "MODS",
    title: "Updating and removing mods",
    body: `
<p class="hp-lead">New version out? Swap the chrome. Done with a mod? Pull it.</p>
<h3>Update a mod</h3>
<ol>
<li>On the mod's Nexus page click <span class="chip">Manual Download</span> for the new version and save it into your mods folder.</li>
<li>On <a href="#mods" class="hp-go">Mods</a> click <span class="chip">Add mods</span>. The new file's card shows <span class="chip">Update</span> and says which version it replaces.</li>
<li>Click <span class="chip">Update</span>. The mod keeps its on or off setting.</li>
<li>Click <span class="chip">Build now</span>.</li>
</ol>
<p>PatchWire matches the new file to the old mod by the mod number in the file name that Nexus gives it. A file without that name is treated as a different mod. A card that says <span class="chip">Installed</span> means that exact file is already in.</p>
<h3>Remove a mod</h3>
<ol>
<li>On <a href="#mods" class="hp-go">Mods</a>, click the mod under <span class="chip">Downloaded</span>.</li>
<li>Click <span class="chip">Remove</span>, then <span class="chip">Confirm remove</span>. The confirm button goes away after 5 seconds if you do nothing.</li>
<li>Click <span class="chip">Build now</span>. The mod leaves the game at the build.</li>
</ol>
<p>Remove deletes PatchWire's copy of the mod. The file you downloaded stays in your mods folder.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Just want a break from a mod? Switch it off instead. It stays in PatchWire, and you can switch it back on.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Remove and Update change the game only at the next build. Bundled mods cannot be removed, only switched off.</div></div>
`
  },
  {
    id: "files-you-put-in-yourself",
    shard: "07",
    group: "MODS",
    title: "Files you put in yourself",
    body: `
<p class="hp-lead">Maybe you dropped a file into the game folder by hand. PatchWire notices, and keeps its hands off it.</p>
<h3>Not managed by PatchWire</h3>
<p>On <a href="#doctor" class="hp-go">Doctor</a>, a line that says <span class="chip">Not managed by PatchWire</span> names an <span class="chip">.archive</span> file in the game's <span class="chip">archive/Mac/mod</span> folder that PatchWire did not put there. It is yours. PatchWire only ever deletes archive files it placed itself, so your file survives builds, Remove, Reset and Uninstall.</p>
<p>A line about <span class="chip">foreign scripts</span> works the same way. It lists script files in the game's <span class="chip">r6/scripts</span> folder that are outside the <span class="chip">patchwire</span> folder. PatchWire lists them and leaves them alone.</p>
<h3>Name clashes</h3>
<ol>
<li>If you install a download that holds an archive with the same name as one of yours, PatchWire refuses it and says which file it clashes with. Names are compared without caring about capital letters.</li>
<li>If a clash appears later, the build skips that one archive and says so in its output. Your file stays.</li>
<li>To fix it, rename or move your own file in Finder, then install or build again.</li>
</ol>
<p>Two mods that would write the same file also clash. PatchWire refuses the second one and names the first.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Nothing under Not managed is a problem. Doctor lists these files so you know they are there.</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>PatchWire does not check whether files you put in yourself work with the game or with your other mods.</div></div>
`
  },
  {
    id: "save-backups",
    shard: "08",
    group: "KEEPING SAFE",
    title: "Save backups",
    body: `
<p class="hp-lead">Insurance for your playthrough. PatchWire copies your saves before it changes anything.</p>
<h3>Automatic</h3>
<p>While <span class="chip">Back up saves before every build</span> is on (it starts on), every build, and every Launch that builds, begins with a backup of your saves. If your saves have not changed since the newest backup, it skips the new one. PatchWire keeps the newest five of these <span class="chip">Before build</span> backups and deletes older ones. If a backup fails, the build stops so nothing is lost.</p>
<h3>Back up now</h3>
<ol>
<li>Open <a href="#saves" class="hp-go">Saves</a>.</li>
<li>Type a label if you like (up to 60 characters), for example "before the Arasaka heist".</li>
<li>Click <span class="chip">Back up now</span>.</li>
</ol>
<p>Manual backups and <span class="chip">Before restore</span> backups are never deleted automatically.</p>
<h3>Restoring</h3>
<ol>
<li>Quit Cyberpunk 2077. PatchWire refuses to restore while the game is running.</li>
<li>On <a href="#saves" class="hp-go">Saves</a>, find the backup and click <span class="chip">Restore</span>, then <span class="chip">Confirm restore</span>.</li>
<li>PatchWire first backs up your current saves as a <span class="chip">Before restore</span> backup, then replaces every save in the folder with the ones from that backup.</li>
</ol>
<p><span class="chip">Show in Finder</span> reveals a backup file. <span class="chip">Delete</span> removes a backup from your disk for good.</p>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>Steam Cloud: if Steam Cloud is on, Steam may ask which saves to keep the next time you launch. Choose the local ones.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Restore replaces the whole saves folder, not one save. The Before restore backup is your way back if you picked wrong.</div></div>
`
  },
  {
    id: "doctor-and-fixing-problems",
    shard: "09",
    group: "KEEPING SAFE",
    title: "Doctor and fixing problems",
    body: `
<p class="hp-lead">When the chrome glitches, visit the ripperdoc. <a href="#doctor" class="hp-go">Doctor</a> runs health checks and shows the last build log.</p>
<h3>What the status tags mean</h3>
<ul>
<li><span class="chip">OK</span> is fine.</li>
<li><span class="chip">Warn</span> is worth a look, and often fixes itself with a build.</li>
<li><span class="chip">Fail</span> is broken. Builds or the game may not work until you fix it.</li>
<li><span class="chip">Info</span> is only a note.</li>
</ul>
<p>The number on the Doctor tab in the sidebar counts the Warn and Fail checks.</p>
<h3>Common lines and what to do</h3>
<ul>
<li><strong>game folder, scc, dylib.</strong> The game folder or the redscript compiler is missing. Open <a href="#setup" class="hp-go">Setup</a> and use <span class="chip">Find the game</span> or <span class="chip">Install redscript</span>.</li>
<li><strong>quarantine.</strong> macOS has marked the compiler as downloaded from the internet. The line shows a Terminal command that clears it. PatchWire never runs that command itself; you run it.</li>
<li><strong>stock backup.</strong> Missing: open Setup and click <span class="chip">Build now</span>. If it says the backup does not match, do not delete it. It is the copy PatchWire restores the game's scripts from.</li>
<li><strong>script cache, owned scripts.</strong> What is in the game does not match your mods. Click <span class="chip">Build</span>.</li>
<li><strong>old scripts folder.</strong> A leftover from an older version. The next build removes it.</li>
<li><strong>foreign scripts, archive files.</strong> Files you put in yourself. See <a href="#help/files-you-put-in-yourself">Files you put in yourself</a>.</li>
<li><strong>mod folders.</strong> A mod has a problem and was skipped. The line says which one and why.</li>
<li><strong>game version.</strong> The game's version differs from the one PatchWire recorded with its stock backup, usually after a game update. Only 2.5.0 has been tested.</li>
<li><strong>free disk space.</strong> Under 2 GB free on the game's disk. Free some space.</li>
<li><strong>Steam.</strong> Steam is not running. Start it before you Launch.</li>
<li><strong>steam launch options.</strong> <span class="chip nw">-skipStartScreen</span> is not set. Optional. See the Setup steps.</li>
<li><strong>Save backups.</strong> A Warn means you have saves and no backup. Use <span class="chip">Back up now</span> on <a href="#saves" class="hp-go">Saves</a>.</li>
</ul>
<h3>Last build log</h3>
<p>The log under the checks shows the end of the newest build. Cyan lines are notes, amber lines are warnings and red lines are errors. After a failed build, start with the red lines.</p>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>The terminal version of PatchWire has more Doctor tools: <span class="chip">patchwire doctor</span> with <span class="chip">crash</span>, <span class="chip">safe</span> (builds with every mod off) and <span class="chip">bisect</span> (narrows down which mod causes a problem).</div></div>
<div class="hp-call warn"><span class="hp-ctag">HEADS UP</span><div>The Danger zone at the bottom of Doctor is Reset and Uninstall. Read <a href="#help/reset-and-uninstall">Reset and uninstall</a> before you press either.</div></div>
`
  },
  {
    id: "reset-and-uninstall",
    shard: "10",
    group: "KEEPING SAFE",
    title: "Reset and uninstall",
    body: `
<p class="hp-lead">The off switch. Both live in the Danger zone at the bottom of <a href="#doctor" class="hp-go">Doctor</a>. Both ask you to confirm first.</p>
<h3>Reset to stock</h3>
<p>Click <span class="chip">Reset to stock</span>. PatchWire lists exactly what it will do, then waits for <span class="chip">Confirm reset</span>. The button goes away after 5 seconds if you do nothing.</p>
<p><strong>It removes:</strong></p>
<ul>
<li>The mod-built scripts in the game. The original scripts are put back from the stock backup.</li>
<li>The <span class="chip">patchwire</span> folder in the game's <span class="chip">r6/scripts</span> folder.</li>
<li>The <span class="chip">final.redscripts.bk</span> file.</li>
<li>The archive files PatchWire placed in the game, and no others.</li>
<li>Leftovers from older versions of PatchWire, if there are any.</li>
</ul>
<p><strong>It keeps:</strong> your mods and their settings, your downloaded mods, the compiler files (scc), the stock backup, any files you put in yourself, your saves and your save backups. Build again to put your mods back.</p>
<div class="hp-call danger"><span class="hp-ctag">DANGER</span><div>Reset takes every mod out of the game. Until you build again, the game runs without them.</div></div>
<h3>Uninstall everything</h3>
<p>Type <span class="chip">uninstall</span> in the box to unlock the <span class="chip">Uninstall</span> button. It does everything Reset does, and also deletes:</p>
<ul>
<li>The redscript compiler files (scc and libscc_lib.dylib).</li>
<li>The stock backup of the game's scripts, after putting it back.</li>
<li>PatchWire's build record and its saved choices (the game folder, your mods folder and the save backup switch).</li>
<li>The downloaded redscript in PatchWire's staging folder.</li>
</ul>
<p><strong>It keeps:</strong> your mods and their settings, your downloaded mods, your logs and reports, the files in your mods folder, your saves and your save backups. It does not change Steam, so remove <span class="chip nw">-skipStartScreen</span> from the Launch Options yourself if you want it gone. It does not delete the PatchWire app either.</p>
<p>Uninstall refuses to run while the game is running. When it finishes, close PatchWire and open it again. To use it again, redo the Setup steps. The first build backs up the game's original scripts again.</p>
<div class="hp-call danger"><span class="hp-ctag">DANGER</span><div>Uninstall deletes the stock backup and the compiler. There is no undo button. You can set everything up again from Setup, but you need the internet to download redscript again.</div></div>
<div class="hp-call tip"><span class="hp-ctag">TIP</span><div>Only want to stop using mods for a while? Switch them off on Mods and build. That is much gentler.</div></div>
`
  }
];

if (typeof module !== "undefined") module.exports = HELP_PAGES;
