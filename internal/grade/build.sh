# Compiles the harness for every version, three at a time. The first version
# goes first: if it does not compile, the submission is wrong.
mkdir /tmp/out

compile() {
	(cd "/tmp/work/$1" && go test -c -fuzz=. -vet=off -trimpath \
		-overlay=/tmp/work/overlay.json -o "/tmp/out/$1.test" ./harness) >"/tmp/$1.log" 2>&1 && return
	mkdir /tmp/failed 2>/dev/null || return
	head -c 4000 "/tmp/$1.log" >/tmp/failed/error
	printf %s "$1" >/tmp/failed/version
}

compile 00
n=0
for dir in [0-9][0-9]; do
	[ "$dir" = 00 ] || [ -d /tmp/failed ] && continue
	compile "$dir" &
	n=$((n + 1))
	[ $((n % 3)) = 0 ] && wait
done
wait
if [ -d /tmp/failed ]; then
	exec tar cf - -C /tmp/failed .
fi
exec tar cf - -C /tmp/out .
