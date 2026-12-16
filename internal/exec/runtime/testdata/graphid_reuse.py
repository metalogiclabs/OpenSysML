"""Source-only qualification probe for the OpenSysML counter fixture."""
from pathlib import Path
import re
import sys
import hashlib

def need(ok):
    if not ok:
        raise ValueError("outside the counter fragment")

def tokens(source):
    need(len(source) <= 8192 and source.isascii())
    return re.findall(r"[A-Za-z_][A-Za-z_0-9]*|[0-9]+(?:\.[0-9]+)?|::|:=|>=|\S",source)

def number(word):
    need(re.fullmatch(r"(0|[1-9][0-9]?)\.0",word))
    return int(word[:-2])

def trim(p):
    while len(p)>1 and p[-1]==0:
        p.pop()
    return tuple(p)

def combine(a, op, b):
    out = [0]*(len(a)+len(b)-1)
    if op=="*":
        for i,x in enumerate(a):
            for j,y in enumerate(b):
                out[i+j] += x*y
    else:
        for i,x in enumerate(a):
            out[i] += x
        for j,y in enumerate(b):
            out[j] += y if op=="+" else -y
    need(len(out)<=9 and max(map(abs,out))<=10**6)
    return trim(out)

class Reader:
    def __init__(self,source):
        self.words = tokens(source)
        self.i = 0
    def word(self):
        need(self.i<len(self.words))
        v = self.words[self.i]
        self.i += 1
        return v
    def peek(self):
        return self.words[self.i] if self.i<len(self.words) else ""
    def take(self,s):
        for w in s.split():
            need(self.word()==w)
    def expr(self,atom,depth=0,priority=0):
        need(depth<=20)
        w = self.word()
        if w=="(":
            a = self.expr(atom,depth+1)
            self.take(")")
        elif w[0].isdigit():
            a = (number(w),)
        else:
            a = atom(w)
        order = {"+":1,"-":1,"*":2}
        while order.get(self.peek(),0)>priority:
            op = self.word()
            a = combine(a,op,self.expr(atom,depth+1,order[op]))
        return a

def parse(source,base):
    r = Reader(source)
    r.take("package test { private import ScalarValues :: * ;")
    definitions = {}
    def variable(w):
        need(w=="x")
        return (0,1)
    while r.peek()=="package":
        r.take("package")
        name = r.word()
        need(re.fullmatch("[A-Z]",name) and name not in definitions)
        r.take("{ calc def Scale { in x : Real ; return : Real =")
        definitions[name] = r.expr(variable)
        r.take("; } }")
    r.take("private import")
    pkg = r.word()
    need(pkg in definitions)
    r.take(":: * ;")
    env = {"Scale":definitions[pkg]}
    for _ in range(10):
        r.take("calc def")
        name = r.word()
        if name=="Twice":
            r.take("{ in k : Real ; out d =")
            var = "k"
        else:
            need(re.fullmatch("Relay[0-9]?",name) and name not in env)
            r.take("{ in z : Real ; return : Real =")
            var = "z"
        def call(w):
            need(w in env)
            r.take("( "+var+" )")
            return env[w]
        env[name] = r.expr(call)
        r.take("; }")
        if name=="Twice":
            break
    need("Twice" in env)
    tail = r.words[r.i:]
    template = base[base.index("action"):]
    need(len(tail)==len(template))
    limits = []
    for actual,expected in zip(tail,template):
        if expected=="6.0":
            limits.append(number(actual))
        else:
            need(actual==expected)
    need(len(limits)==2 and limits[0]==limits[1] and 1<=limits[0]<=64)
    return limits[0],env["Twice"]

def evaluate(p,x):
    y = 0
    for a in reversed(p):
        y = y*x+a
    return y

def signature(src,base):
    limit,p = parse(src,base)
    row = [evaluate(p,i) for i in range(1,len(p)+1)]
    coefficients = []
    while row:
        coefficients.append(row[0])
        row = [y-x for x,y in zip(row,row[1:])]
    # Nonnegative forward differences certify monotonicity on positive integers.
    need(all(x>=0 for x in coefficients[1:]) and evaluate(p,64)>=limit)
    lo,hi = 1,64
    while lo<hi:
        mid = (lo+hi)//2
        if evaluate(p,mid)>=limit:
            hi = mid
        else:
            lo = mid+1
    return lo,trim(coefficients[:lo])

def decision(old,new,base):
    try:
        return "REUSE" if signature(old,base)==signature(new,base) else "RECHECK"
    except ValueError:
        return "UNKNOWN"

if __name__=="__main__":
    fixture = Path(sys.argv[1]).read_text().strip()+"\n"
    need(hashlib.sha256(fixture.encode()).hexdigest()=="734153131d3e95363b601d75ac7aa07058b5290dce1ef29a264e48f9ddb8d603")
    base = tokens(fixture)
    if len(sys.argv)==4:
        print(decision(Path(sys.argv[2]).read_text(),Path(sys.argv[3]).read_text(),base))
    else:
        # NUL separates complete single-file fixtures. Unknown inputs are never pooled.
        groups = {}
        for i,src in enumerate(sys.stdin.read().split("\0")):
            try:
                print(groups.setdefault(signature(src,base),i))
            except ValueError:
                print(-1)
