# Runs the compiled harness: first as an ordinary test, with the seeds or with
# one stored input, and then, if there is a fuzzing budget, as a fuzz test.
# Every version gets the same commands, so the program cannot tell from them
# which version it has.
#   run.sh <target> <input or empty> <executions> <seconds> <minimizing>
mkdir /tmp/run /tmp/run/cache /tmp/out
cd /tmp/run
tar xf -

limited() {
	log=$1
	seconds=$2
	shift 2
	timeout -s KILL "$seconds" ./harness.test "$@" >"/tmp/run/$log" 2>&1 </dev/null
	echo $? >"/tmp/out/$log.code"
	tail -c 3000 "/tmp/run/$log" >"/tmp/out/$log.log"
}

pattern="^$1\$"
[ -n "$2" ] && pattern="$pattern/^$2\$"
limited test 30 -test.run="$pattern"
if [ "$3" != 0 ]; then
	limited fuzz "$4" -test.run='^$' -test.fuzz="^$1\$" -test.fuzztime="$3x" \
		-test.fuzzminimizetime="$5" -test.parallel=1 -test.fuzzcachedir=/tmp/run/cache
	found=$(ls "testdata/fuzz/$1" 2>/dev/null | head -n 1)
	[ -n "$found" ] && head -c 1000000 "testdata/fuzz/$1/$found" >/tmp/out/input
fi
exec tar cf - -C /tmp/out .
