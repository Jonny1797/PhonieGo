# PhonieGo

A music box for home use: placing a card on it plays music, and a few buttons and a web UI do the rest.

## Language

**Box**:
One physical, independent player with its own music, cards and settings.
_Avoid_: Phoniebox (the project PhonieGo replaces), device, jukebox

**Card**:
An NFC tag that can be placed on the reader of a box.
_Avoid_: Tag (means song metadata), chip, figure

**Registered card**:
A card that the box knows and that has an assignment.
_Avoid_: Saved card, configured card

**Assignment**:
What a registered card does when it is placed: optional music with its play options, plus optional commands.
_Avoid_: Mapping, link

**Play options**:
The part of an assignment that says how its music plays: shuffled or in order, resuming or from the beginning, and at which volume.
_Avoid_: Actions, card settings

**Command**:
Something the box can be told to do other than play particular music, such as shutting down or starting a sleep timer.
_Avoid_: Action, function

**Assigning**:
Choosing music in the web UI and then placing a card to give it that assignment. The box waits for the card for 60 seconds, and the card doesn't play meanwhile.
_Avoid_: Registering (what happens to the card), pairing, linking

**Checking**:
Placing cards to see their assignments in the web UI without running them.
_Avoid_: Test mode, preview, dry run

**Broken card**:
A registered card whose assigned music no longer exists on the box.
_Avoid_: Invalid card, unknown card (a card that isn't registered)

**Resume position**:
The place where a registered card's playback continues, including the song order if it was shuffled or changed in the web UI. It belongs to the card, not to the music, and exists as long as the card is registered.
_Avoid_: Bookmark, progress

**Hold mode**:
The card mode of a box in which removing a card pauses the music it started, and placing it again resumes. Playback can still be continued without the card, by a button or in the web UI.
_Avoid_: Place mode

**Tap mode**:
The card mode of a box in which removing a card has no effect, and placing the same card again toggles between pause and resume.
_Avoid_: Swipe mode

**Button combination**:
Two or more buttons pressed together, treated as a button of its own.
_Avoid_: Chord, shortcut

**Album**:
Songs with the same album name and album artist in their metadata, regardless of which folders they are in. Songs without an album artist form their own album per album name, separate from albums of the same name that have one.
_Avoid_: Using "album" for a folder

**PIN**:
An optional code of 4 to 8 digits with which an adult unlocks a browser to change cards, music or settings, to check for, install or undo updates, or to shut the box down. Playback and volume never need it.
_Avoid_: Password, lock code

**Folder**:
A directory of songs on the box, regardless of their metadata.
_Avoid_: Album, playlist

**Mute**:
Silencing every sound of the box while its music goes on unheard. Only the web UI or a restart ends it: cards and buttons can't.
_Avoid_: Pause (stops the music), volume 0

**Sleep timer**:
A chosen time after which the music fades out and pauses. It doesn't switch the box off: the box is then idle and shuts down as usual.
_Avoid_: Idle shutdown

**Idle**:
The state of a box on which nothing is playing or the music is muted, nobody is using a card, button or the web UI, and no upload or update is running. A card lying on the reader or an open web UI page doesn't count as use.
_Avoid_: Inactive, standby

**Hotspot**:
The Wi-Fi network that the box opens itself, with the name of the box and a password, when it finds no known Wi-Fi. An adult joins it with a phone to reach the web UI, and can choose a Wi-Fi there for the box to join: the hotspot closes for the attempt and comes back if it fails. It closes by itself when no device uses it.
_Avoid_: Access point, AP mode, setup network

**Known Wi-Fi**:
A Wi-Fi network that the box has a login for and joins by itself when it is nearby. Adults see the known networks in the settings, add them (the box saves the login without trying it while it is connected) and remove them.
_Avoid_: Saved network, remembered Wi-Fi, profile
