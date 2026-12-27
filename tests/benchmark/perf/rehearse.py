"""Run the real isolated harness offline. Canned interactions are never observations."""
import subprocess
import benchmark as b


class Transcript:
    def __init__(self, answers):
        self.answers=iter(answers)

    def call(self, model, messages):
        answer = next(self.answers)
        if len(messages)>=3 and "echo isolated" in messages[-2]["content"]:
            assert messages[-1]["content"].strip()=="isolated"
        return answer,[10,1,0,0]


def main():
    image=subprocess.check_output(["docker","image","inspect","takumi-pilot-rehearsal:local",
                                   "--format","{{.Id}}"],text=True).strip()
    fixtures={
        "fix-build-error": ["cp shared/port.go app/port.go","FINAL fixed"],
        "scoped-rebuild": ["takumi build shared app","FINAL app shared"],
        "understand-structure": ["MCP","FINAL app shared unrelated"],
        "find-utility": ["ls shared","FINAL shared/math.go"],
        "implement-feature": ["cp shared/math.go app/math.go","FINAL implemented"]}
    for name,answers in fixtures.items():
        arm="D" if name=="understand-structure" else "C"
        trial=dict(scenario=name,language="go",model="offline",arm=arm,mcp=False,**dict.fromkeys(b.CATEGORIES))
        b.run(trial,Transcript(answers),image)
        if not trial["correct"] or trial["mcp"]!=(arm=="D"):
            raise ValueError(name)
        print(name,"offline path passed")
    bad=dict(scenario="fix-build-error",language="go",model="offline",arm="A",mcp=False,**dict.fromkeys(b.CATEGORIES))
    b.run(bad,Transcript(["test ! -e /fixture.py && test ! -S /var/run/docker.sock && test -z \"$ANTHROPIC_API_KEY\" && echo isolated","FINAL fixed"]),image)
    if bad["correct"]:
        raise ValueError("unchanged broken source was accepted")
    print("Untouched negative fixture rejected. No measurements written")


if __name__=="__main__":
    main()
