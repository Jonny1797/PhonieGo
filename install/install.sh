#!/bin/bash
# Installs PhonieGo on a freshly flashed Raspberry Pi OS Lite (64-bit). See docs/install.md.
# It asks nothing. Running it again repairs or changes an installation and keeps the data.
set -euo pipefail

usage() {
    cat <<'EOF'
Usage: install.sh [options]   (as root)
  --name NAME              box name, reachable as http://NAME.local (default: phoniego)
  --amp-pin GPIO           enables the amplifier of the tested box (default: 8)
  --sound-card ID          ALSA ID of another sound card, see /proc/asound/cards. Without --sound-overlay
                           the script leaves the sound setup of the system alone (USB, headphone jack)
  --sound-overlay OVERLAY  device tree overlay of that sound card, with its parameters, such as
                           hifiberry-dac or iqaudio-dacplus,unmute_amp. Needs --sound-card
  --reader-cs-pin GPIO     chip select of the card reader (default: 7)
  --reader-reset-pin GPIO  reset of the card reader (default: 25)
  --hardware-on            leave HDMI, onboard audio, Bluetooth and camera detection on. The box then starts more
                           slowly. They also stay on with --sound-card without --sound-overlay
  --version TAG            release to install, such as v1.2.3 (default: the latest)
  --files FOLDER           install the release files in this folder instead of downloading them
  --dry-run                check the options and show what would be configured, changing nothing
Without --sound-card, the sound is that of the tested box: the MAX98357A amplifier of the Loud HAT.
EOF
}

repo=https://github.com/Jonny1797/PhonieGo
app=/opt/phoniego
data=/data
label='phoniego-data'
started_file=/run/phoniego-started # exists once the startup sound plays
boot=${PHONIEGO_BOOT:-/boot/firmware} # the variable is for the tests
config=$boot/config.txt
cmdline=$boot/cmdline.txt
fstab=${PHONIEGO_FSTAB:-/etc/fstab} # for the tests too
off_mark='#PhonieGo off# ' # before the lines of config.txt that we turn off

# What the boot test found to delay the startup sound, see docs/boot-test.md.
trim_generators=(cloud-init-generator rpi-swap-generator zram-generator
    systemd-hibernate-resume-generator systemd-gpt-auto-generator systemd-sysv-generator systemd-debug-generator
    systemd-cryptsetup-generator systemd-veritysetup-generator systemd-integritysetup-generator)
trim_services=(NetworkManager-wait-online keyboard-setup console-setup e2scrub_reap bluetooth
    rpi-eeprom-update udisks2 systemd-pstore)
# Jobs that write to the system, which is read-only.
off_timers=(apt-daily apt-daily-upgrade dpkg-db-backup logrotate man-db)
root_sectors=$((8 * 1024 * 1024 * 2))     # 8 GiB in sectors of 512 bytes
min_data_sectors=$((1 * 1024 * 1024 * 2)) # 1 GiB

die() { echo "install.sh: $*" >&2; exit 1; }
step() { echo "== $*"; }

parse_options() {
    name=phoniego amp=8 cs=7 reset=25 version='' files='' sound_card='' sound_overlay='' amp_given='' dry_run='' hardware_off=1
    while [ $# -gt 0 ]; do
        case $1 in
            -h | --help) usage; exit 0 ;;
            --dry-run) dry_run=1; shift; continue ;;
            --hardware-on) hardware_off=''; shift; continue ;;
            --name | --amp-pin | --reader-cs-pin | --reader-reset-pin | --version | --files | \
                --sound-card | --sound-overlay)
                [ $# -ge 2 ] && [ -n "$2" ] || die "$1 needs a value" ;;
            *) usage >&2; die "unknown option $1" ;;
        esac
        case $1 in
            --name) name=$2 ;;
            --amp-pin) amp=$2 amp_given=1 ;;
            --sound-card) sound_card=$2 ;;
            --sound-overlay) sound_overlay=$2 ;;
            --reader-cs-pin) cs=$2 ;;
            --reader-reset-pin) reset=$2 ;;
            --version) version=$2 ;;
            --files) files=$2 ;;
        esac
        shift 2
    done
    [[ $name =~ ^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$ ]] ||
        die "the box name may only contain a-z, 0-9 and -, and must not start or end with -"
    [[ $version =~ ^[A-Za-z0-9.-]*$ ]] || die "$version is not a release tag"
    [[ $sound_card =~ ^[A-Za-z0-9_-]*$ ]] || die "$sound_card is not an ALSA ID (letters, digits, _ and -)"
    [[ $sound_overlay =~ ^([A-Za-z0-9_-]+(,[A-Za-z0-9_.=-]+)*)?$ ]] ||
        die "$sound_overlay is not an overlay with parameters, such as iqaudio-dacplus,unmute_amp"
    [ -z "$sound_overlay" ] || [ -n "$sound_card" ] ||
        die "--sound-overlay needs --sound-card with the ALSA ID of that sound card"
    [ -z "$sound_card" ] || [ -z "$amp_given" ] ||
        die "--amp-pin is the amplifier of the tested box and makes no sense with --sound-card"

    # A sound card without an overlay may be the onboard audio or HDMI.
    [ -z "$sound_card" ] || [ -n "$sound_overlay" ] || hardware_off=''

    # Only the HAT of the tested box is known to use pins. Another sound card is
    # the owner's business: its overlay says which pins it takes.
    local pin pins=("$cs" "$reset")
    [ -n "$sound_card" ] || pins+=("$amp")
    for pin in "${pins[@]}"; do
        [[ $pin =~ ^([0-9]|1[0-9]|2[0-7])$ ]] || die "$pin is not a GPIO number (0 to 27)"
        case $pin in
            9 | 10 | 11) die "GPIO $pin is used by the card reader's SPI bus" ;;
            18 | 19 | 20 | 21) [ -n "$sound_card" ] || die "GPIO $pin is used by the sound of the HAT" ;;
        esac
    done
    used_pins="$cs=the chip select of the card reader,$reset=the reset of the card reader"
    used_pins+=",9=the SPI bus of the card reader,10=the SPI bus of the card reader,11=the SPI bus of the card reader"
    [ "$cs" != "$reset" ] || die "the chip select and reset need different pins"
    if [ -z "$sound_card" ]; then
        used_pins+=",$amp=the enable pin of the amplifier"
        used_pins+=",18=the sound of the HAT,19=the sound of the HAT,20=the sound of the HAT,21=the sound of the HAT"
        [ "$amp" != "$cs" ] && [ "$amp" != "$reset" ] ||
            die "the amplifier, chip select and reset need three different pins"
    fi
}

# is_blank tells whether a partition holds nothing. The exit code of blkid
# doesn't tell: it also succeeds for a blank partition.
is_blank() { [ -z "$(blkid -p -s TYPE -s PTTYPE -o value "$1")" ]; }

# Everything here only looks. Nothing is changed before all checks have passed.
check_system() {
    [ "$(id -u)" = 0 ] || die "run this as root, with sudo"
    [ "$(dpkg --print-architecture)" = arm64 ] && [ -f "$config" ] && [ -f "$cmdline" ] ||
        die "this needs the 64-bit Raspberry Pi OS Lite"

    local root disk_sectors root_start root_size
    root=$(basename "$(findmnt -no SOURCE /)")
    disk=$(lsblk -no PKNAME "/dev/$root")
    [ -n "$disk" ] && [ "$(cat "/sys/class/block/$root/partition")" = 2 ] ||
        die "unexpected partitions: the system isn't on the second one"
    root_part=/dev/$root
    data_part=/dev/${root%2}3
    root_start=$(cat "/sys/class/block/$root/start")
    root_size=$(cat "/sys/class/block/$root/size")
    disk_sectors=$(cat "/sys/class/block/$disk/size")
    data_start=$((root_start + root_sectors))
    disk=/dev/$disk

    # The first boot deletes "resize" from cmdline.txt after it has grown the
    # partition, so the size of the partition is what tells.
    if [ "$root_size" -gt "$root_sectors" ] || grep -qw resize "$cmdline"; then
        die "the SD card wasn't prepared: the system partition was or will be grown to the whole card.
Nothing was changed. Flash the card again and delete the word \"resize\" from cmdline.txt
on the card before its first boot. See $repo/blob/main/docs/install.md"
    fi
    if [ -b "$data_part" ]; then
        # Made by an earlier run, maybe one that was interrupted before formatting.
        local found
        found=$(blkid -p -s LABEL -o value "$data_part" || true)
        [ "$found" = $label ] ||
            { [ "$(cat "/sys/class/block/${data_part#/dev/}/start")" = "$data_start" ] && is_blank "$data_part"; } ||
            die "$data_part exists but isn't a PhonieGo data partition"
    elif [ $((disk_sectors - data_start)) -lt $min_data_sectors ]; then
        die "the SD card is too small: it needs 8 GiB for the system and at least 1 GiB for the data"
    fi
}

# fetch puts the release files into $tmp and checks them.
fetch() {
    local url sum file
    if [ -n "$files" ]; then
        cp "$files"/* "$tmp/"
    else
        url=$repo/releases/latest/download
        [ -z "$version" ] || url=$repo/releases/download/$version
        curl -fsSL --retry 3 -o "$tmp/SHA256SUMS" "$url/SHA256SUMS" ||
            die "can't download the release ${version:-(latest)} from $repo"
    fi
    [ -f "$tmp/SHA256SUMS" ] || die "SHA256SUMS is missing"
    while read -r sum file; do
        file=${file#\*}
        case $file in
            */*) continue ;;
            phoniego-*_linux_arm64) phoniego=$tmp/$file ;;
            mpd-*_linux_arm64.tar.xz) mpd=$tmp/$file ;;
            *) continue ;;
        esac
        [ -n "$files" ] || curl -fsSL --retry 3 -o "$tmp/$file" "$url/$file" || die "can't download $file"
        echo "$sum  $tmp/$file" | sha256sum -c --quiet - || die "$file is damaged"
    done <"$tmp/SHA256SUMS"
    [ -n "${phoniego:-}" ] && [ -n "${mpd:-}" ] || die "the release has no PhonieGo or no MPD for this system"
    mkdir "$tmp/mpd"
    tar xJf "$mpd" -C "$tmp/mpd" --no-same-owner
}

# make_writable lets a box be installed again whose system is read-only. It
# stays writable until the restart that every installation ends with.
make_writable() {
    mount -o remount,rw /
    ! mountpoint -q "$boot" || mount -o remount,rw "$boot"
}

make_partitions() {
    # The kernel keeps using the disk meanwhile, so it is told separately, by partx.
    echo ",$root_sectors" | sfdisk --quiet --force --no-reread --no-tell-kernel -N 2 "$disk"
    if [ ! -b "$data_part" ]; then
        # The start is given: sfdisk would choose the gap before the first partition.
        # Wiping removes a data partition from before the card was flashed again.
        echo "$data_start,,L" | sfdisk --quiet --force --no-reread --no-tell-kernel \
            --wipe-partitions always --append "$disk"
    fi
    partx --update "$disk"
    udevadm settle
    resize2fs "$root_part"
    ! is_blank "$data_part" || mkfs.ext4 -q -F -m 0 -L $label "$data_part"
    udevadm settle

    mkdir -p $data
    mountpoint -q $data || mount -t ext4 -o noatime "$data_part" $data
    # The owner copies music over SSH.
    install -d -o "${SUDO_USER:-root}" -g "$(id -gn "${SUDO_USER:-root}")" $data/music
}

install_packages() {
    # On the first boot, cloud-init may still be installing packages.
    ! command -v cloud-init >/dev/null || cloud-init status --wait >/dev/null || true
    export DEBIAN_FRONTEND=noninteractive
    # On a read-only system, /var/tmp is in memory and too small to build an initramfs.
    export TMPDIR=/var/cache/phoniego-apt
    rm -rf $TMPDIR
    install -d -m 1777 $TMPDIR
    # Finishes an earlier run that was interrupted here.
    dpkg --configure -a
    # A fresh system may be updating its package lists by itself right now.
    local try
    for try in 1 2 3 4 5 6; do
        ! apt-get update || break
        [ "$try" -lt 6 ] || die "can't update the package lists"
        sleep 10
    done
    local packages
    mapfile -t packages <"$tmp/mpd/runtime-packages.txt"
    apt-get -o DPkg::Lock::Timeout=300 install -y --no-install-recommends "${packages[@]}" avahi-daemon
    rm -rf $TMPDIR
    unset TMPDIR
}

# put installs a file so that a power cut leaves the old or the new one.
put() {
    install -m "$1" "$2" "$3.new"
    sync "$3.new"
    mv "$3.new" "$3"
}

# link points $2 at $1 so that a power cut leaves the old or the new link.
link() {
    ln -sfn "$1" "$2.new"
    mv -T "$2.new" "$2"
}

# new_service puts the service into $tmp/phoniego.service.
#
# It starts long before the normal services: it doesn't wait for the network, a
# login or the rest of the system. It also mounts the data partition itself,
# because systemd does that only once udev has reported the partition, which
# takes seconds; the kernel knows it from the start. After=data.mount doesn't
# delay the start: it makes systemd stop the program before it unmounts.
new_service() {
    local sound_id=${sound_card:-MAX98357A}
    # fsck: 0 and 1 mean that the partition is fine or was repaired.
    local mount_data="mountpoint -q $data || { { fsck.ext4 -p $data_part || [ \$\$? = 1 ]; } && mount -t ext4 -o noatime $data_part $data; }"
    cat >"$tmp/phoniego.service" <<EOF
[Unit]
Description=PhonieGo
DefaultDependencies=no
After=data.mount
Conflicts=shutdown.target
Before=shutdown.target
StartLimitIntervalSec=0

[Service]
Environment=PHONIEGO_STARTED_FILE=$started_file
ExecStartPre=/bin/sh -c '$mount_data'
# Repairing the partition may take long.
TimeoutStartSec=infinity
ExecStart=$app/current/phoniego -data $data -listen :80 -mpd $app/current/mpd -spi /dev/spidev0.0 -gpio /dev/gpiochip0 -used-pins '$used_pins' -sound-card $sound_id -power-off /usr/sbin/poweroff
Restart=on-failure
RestartSec=1

[Install]
WantedBy=sysinit.target
EOF
}

# new_wait puts a setting for systemd-udev-trigger.service into $tmp/wait.conf.
# That service loads the drivers of all hardware, such as Wi-Fi and video, which
# would slow down the startup sound. If PhonieGo fails, it waits for 10 s.
new_wait() {
    cat >"$tmp/wait.conf" <<EOF
[Service]
ExecStartPre=-/usr/bin/timeout 10 /bin/sh -c 'until [ -e $started_file ]; do sleep 0.1; done'
EOF
}

install_programs() {
    # Each release has its own folder, so that "phoniego update" can keep the
    # previous one. See internal/update.
    local version rel
    version=$(basename "$phoniego")
    version=${version#phoniego-}
    version=${version%_linux_arm64}
    rel=$app/releases/$version
    mkdir -p $app/releases
    rm -rf "$rel.new"
    mkdir "$rel.new"
    install -m 755 "$phoniego" "$rel.new/phoniego"
    install -m 755 "$tmp/mpd/mpd" "$rel.new/mpd"
    if ldd "$rel.new/mpd" | grep 'not found'; then die "MPD misses libraries"; fi
    sync -f "$rel.new/mpd"
    if [ "$(readlink -f $app/current)" != "$(readlink -f "$rel")" ]; then
        rm -rf "$rel"
        mv "$rel.new" "$rel"
        link "releases/$version" $app/current
    else
        rm -rf "$rel.new" # the same version is running: repairing doesn't replace it
    fi
    # Files of an installation from before releases had folders.
    rm -f $app/phoniego $app/mpd
    # "phoniego update" and "phoniego rollback" on the command line.
    ln -sfn $app/current/phoniego /usr/local/bin/phoniego

    new_service
    put 644 "$tmp/phoniego.service" /etc/systemd/system/phoniego.service
    systemctl daemon-reload
    systemctl enable phoniego.service
}

# new_fstab puts the fstab with a read-only system into $tmp/fstab. The kernel
# mounts the system partition read-only, and systemd then applies these options.
#
# Temporary files of the system live in memory. /tmp already does. NetworkManager
# keeps its leases in its folder; the Wi-Fi logins are elsewhere, in /etc.
new_fstab() {
    # Older versions of this script let systemd mount the data partition.
    awk -v data=$data '
        /^# PhonieGo begin$/, /^# PhonieGo end$/ { next }
        /^[[:space:]]*#/ { print; next }
        $2 == data { next }
        $2 == "/" || $2 == "/boot/firmware" {
            n = split($4, option, ",")
            $4 = "ro"
            for (i = 1; i <= n; i++) if (option[i] !~ /^(defaults|rw|ro)$/) $4 = $4 "," option[i]
        }
        { print }' "$fstab" >"$tmp/fstab"
    cat >>"$tmp/fstab" <<EOF
# PhonieGo begin
tmpfs /var/log tmpfs nosuid,nodev,mode=755,size=16M 0 0
tmpfs /var/tmp tmpfs nosuid,nodev,mode=1777,size=64M 0 0
tmpfs /var/lib/NetworkManager tmpfs nosuid,nodev,mode=700,size=4M 0 0
# PhonieGo end
EOF
}

# new_journal puts the settings of the system log into $tmp/journal.conf.
new_journal() {
    cat >"$tmp/journal.conf" <<EOF
[Journal]
Storage=volatile
RuntimeMaxUse=16M
EOF
}

# new_wifi puts a service that brings an offline box back into its Wi-Fi into
# $tmp/wifi.service, and the timer that runs it into $tmp/wifi.timer.
#
# After a few failed attempts, such as while the router starts, NetworkManager
# asks for a new password and never tries that login again. The read-only
# system makes this more likely, because NetworkManager forgets at every start
# which logins have worked. Logins that don't connect by themselves are left
# alone. A failed attempt isn't an error: the timer tries again.
new_wifi() {
    cat >"$tmp/wifi.service" <<'EOF'
[Unit]
Description=Bring PhonieGo back into its Wi-Fi

[Service]
Type=oneshot
Environment=LC_ALL=C
ExecStart=/bin/sh -c 'nmcli -g TYPE,STATE device | grep -qx wifi:disconnected || exit 0; nmcli -g UUID,TYPE,AUTOCONNECT,AUTOCONNECT-PRIORITY connection show | grep :802-11-wireless:yes: | sort -t : -k 4,4nr | while IFS=: read -r uuid rest; do nmcli -w 45 connection up uuid "$$uuid" </dev/null && break; done; exit 0'
EOF
    cat >"$tmp/wifi.timer" <<'EOF'
[Unit]
Description=Bring PhonieGo back into its Wi-Fi

[Timer]
OnBootSec=60
OnUnitInactiveSec=60
AccuracySec=10

[Install]
WantedBy=timers.target
EOF
}

keep_wifi() {
    new_wifi
    put 644 "$tmp/wifi.service" /etc/systemd/system/phoniego-wifi.service
    put 644 "$tmp/wifi.timer" /etc/systemd/system/phoniego-wifi.timer
    systemctl daemon-reload
    systemctl enable phoniego-wifi.timer
}

# prepare_read_only changes what couldn't work on a read-only system. The
# system becomes read-only with the next start, through fstab.
prepare_read_only() {
    local timer
    new_journal
    mkdir -p /etc/systemd/journald.conf.d
    put 644 "$tmp/journal.conf" /etc/systemd/journald.conf.d/phoniego.conf
    for timer in "${off_timers[@]}"; do
        ! systemctl cat "$timer.timer" >/dev/null 2>&1 || systemctl disable --quiet "$timer.timer"
    done
    # NetworkManager writes the DNS servers of the current network here. It
    # leaves a link to its own file alone.
    [ ! -e /run/NetworkManager/resolv.conf ] || link /run/NetworkManager/resolv.conf /etc/resolv.conf
    # Last, so that an interrupted installation doesn't leave a box that is
    # read-only but not prepared for it.
    new_fstab
    put 644 "$tmp/fstab" "$fstab"
    systemctl daemon-reload
}

# new_config puts the config.txt with our block replaced into $tmp/config.txt,
# so that running the script again changes the pins and the sound card. Lines
# that an earlier run turned off are restored first.
new_config() {
    local unwanted='auto_initramfs=1'
    [ -z "$hardware_off" ] ||
        unwanted+='|dtparam=audio=on|camera_auto_detect=1|display_auto_detect=1|dtoverlay=vc4-kms-v3d|max_framebuffers=2'
    sed -E -e '/^# PhonieGo begin$/,/^# PhonieGo end$/d' -e "s/^$off_mark//" -e "s/^($unwanted)\$/$off_mark\1/" \
        "$config" >"$tmp/config.txt"
    {
        echo "# PhonieGo begin"
        echo "[all]"
        echo "dtparam=spi=on"
        if [ -z "$sound_card" ]; then
            echo "dtoverlay=max98357a,sdmode-pin=$amp"
        elif [ -n "$sound_overlay" ]; then
            echo "dtoverlay=$sound_overlay"
        fi
        echo "dtoverlay=spi0-1cs,cs0_pin=$cs"
        echo "gpio=$reset=op,dh"
        [ -z "$hardware_off" ] || printf '%s\n' dtoverlay=disable-bt disable_splash=1 boot_delay=0
        echo "# PhonieGo end"
    } >>"$tmp/config.txt"
}

# new_cmdline puts the kernel's options into $tmp/cmdline.txt: no messages on
# the slow serial console, and few on the screen.
new_cmdline() {
    local word words=()
    for word in $(<"$cmdline"); do
        case $word in
            console=serial0,* | quiet | loglevel=*) ;;
            *) words+=("$word") ;;
        esac
    done
    echo "${words[*]} quiet loglevel=3" >"$tmp/cmdline.txt"
}

# new_modules puts the drivers that are loaded early into $tmp/modules.conf.
# Otherwise they come only when udev finds the hardware.
new_modules() {
    {
        [ -n "$sound_card" ] || printf '%s\n' snd_soc_bcm2835_i2s snd_soc_max98357a snd_soc_simple_card
        printf '%s\n' spi_bcm2835 spidev
    } >"$tmp/modules.conf"
}

set_hardware() {
    new_config
    new_cmdline
    new_modules
    put 644 "$tmp/modules.conf" /etc/modules-load.d/phoniego.conf
    put 644 "$tmp/cmdline.txt" "$cmdline"
    put 644 "$tmp/config.txt" "$config"
}

trim_boot() {
    local unit wait_dir=/etc/systemd/system/systemd-udev-trigger.service.d
    # Another sound card may need the drivers that would wait.
    if [ -z "$sound_card" ]; then
        new_wait
        mkdir -p $wait_dir
        put 644 "$tmp/wait.conf" $wait_dir/phoniego.conf
    else
        rm -f $wait_dir/phoniego.conf
    fi
    mkdir -p /etc/systemd/system-generators
    for unit in "${trim_generators[@]}"; do
        ln -sfn /dev/null "/etc/systemd/system-generators/$unit"
    done
    for unit in "${trim_services[@]}"; do
        # Not every system has all of them.
        ! systemctl cat "$unit.service" >/dev/null 2>&1 || systemctl disable --quiet "$unit.service"
    done
}

set_name() {
    # cloud-init would set the name from the SD card again at every boot.
    [ ! -d /etc/cloud ] || touch /etc/cloud/cloud-init.disabled
    sed '/^127\.0\.1\.1[[:space:]]/d' /etc/hosts >"$tmp/hosts"
    printf '127.0.1.1\t%s\n' "$name" >>"$tmp/hosts"
    put 644 "$tmp/hosts" /etc/hosts
    hostnamectl set-hostname "$name"
}

main() {
    parse_options "$@"
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    if [ -n "$dry_run" ]; then
        [ ! -f "$config" ] || { new_config; echo "== $config"; cat "$tmp/config.txt"; }
        [ ! -f "$cmdline" ] || { new_cmdline; echo "== $cmdline"; cat "$tmp/cmdline.txt"; }
        new_modules
        echo "== drivers loaded early"
        cat "$tmp/modules.conf"
        echo "== systemd generators turned off: ${trim_generators[*]}"
        echo "== services turned off: ${trim_services[*]}"
        echo "== timers turned off: ${off_timers[*]}"
        [ ! -f "$fstab" ] || { new_fstab; echo "== $fstab"; cat "$tmp/fstab"; }
        new_journal
        echo "== system log"
        cat "$tmp/journal.conf"
        data_part=/dev/mmcblk0p3 # what it is on an SD card
        new_service
        echo "== phoniego.service"
        cat "$tmp/phoniego.service"
        [ -n "$sound_card" ] || { new_wait; echo "== systemd-udev-trigger.service"; cat "$tmp/wait.conf"; }
        new_wifi
        echo "== phoniego-wifi.service"
        cat "$tmp/wifi.service"
        echo "== phoniego-wifi.timer"
        cat "$tmp/wifi.timer"
        echo "== sound card: ${sound_card:-MAX98357A}"
        echo "== used pins: $used_pins"
        return
    fi
    check_system
    step "Getting PhonieGo"
    fetch
    step "Setting up the partitions"
    make_writable
    make_partitions
    step "Installing packages"
    install_packages
    step "Installing PhonieGo"
    install_programs
    set_hardware
    set_name
    trim_boot
    keep_wifi
    prepare_read_only
    sync
    step "Done. Restart with: sudo reboot"
    echo "   Then open http://$name.local"
}

# In a function and without input, so that "curl | bash" neither runs half a
# script nor lets a program swallow the rest of it.
main "$@" </dev/null
