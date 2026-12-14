describe("extended operands", function()
	describe("nil coalesce", function()
		it("supports const folding", function()
			assert.Eq(false, false ?? true)
			assert.Eq("default", nil ?? "default")
			assert.Eq("", "" ?? "default")
			assert.Eq(0, 0 ?? 42)
		end)

		it("supports call during runtime", function()
			local zero, fzero, f, nothing = 0, 0.0, false, nil
			assert.Eq(0, zero ?? 42)
			assert.Eq(0.0, fzero ?? 42)
			assert.Eq(false, f ?? true)
			assert.Eq("d", nothing ?? "d")
			assert.Eq(3, nil ?? nothing ?? 3)
			assert.Eq(3, 1 + (nothing ?? 2))

			local hit = false
			if nothing ?? true then
				hit = true
			end
			assert.Eq(true, hit)
		end)

		it("ensures that rhs not evaluated", function()
			local called = false
			local function side()
				called = true
				return 1
			end
			local five = 5
			assert.Eq(5, five ?? side())
			assert.Eq(false, called)
			local nothing = nil
			assert.Eq(1, nothing ?? side())
			assert.Eq(true, called)
		end)

		it("ensures that calls lhs", function()
			local function nilFirst()
				return nil, 2
			end
			local function valFirst()
				return 1, 2
			end
			assert.Eq("d", nilFirst() ?? "d")
			assert.Eq(1, valFirst() ?? "d")
		end)

		it("supports eq metamethod", function()
			local tbl = setmetatable({}, {
				__eq = function()
					return true
				end,
			})
			assert.Eq(true, rawequal(tbl, tbl ?? "fallback"))
		end)
	end)

	describe("safe navigation", function()
		it("get", function()
			local tbl = {
				foo = {
					bar = 22
				}
			}
			local missing = nil
			local key = "foo"

			assert.Eq(22, tbl.foo.bar)
			assert.Eq(22, tbl?.foo?.bar)
			assert.Eq(22, tbl?.[key]?.["bar"])
			assert.Nil(tbl?.name)
			assert.Nil(tbl?.foo?.name)
			assert.Nil(tbl?.name?.bar)
			assert.Nil(missing?.foo)
			assert.Nil(missing?.[key])
		end)

		it("upvalue", function()
			local tbl = {foo = 1}
			local missing = nil
			local function get()
				return tbl?.foo, missing?.foo
			end
			local a, b = get()
			assert.Eq(1, a)
			assert.Nil(b)
		end)

		it("assign", function()
			local tbl = {foo = {}}
			local missing = nil

			tbl?.foo?.name = "bobby"
			tbl?.foo?.bar?.name = "bobby"
			tbl?.["foo"]?.age = 3
			missing?.name = "bobby"

			assert.Eq("bobby", tbl?.foo?.name)
			assert.Eq(3, tbl.foo.age)
			assert.Nil(tbl.foo.bar)
			assert.Nil(missing)
		end)

		it("assign skips rhs", function()
			local tbl = { foo = {} }
			local missing = nil
			local calls = 0
			local function side()
				calls += 1
				return "v"
			end

			missing?.name = side()
			tbl?.absent?.name = side()
			missing?.[side()] = 1
			assert.Eq(0, calls)

			tbl?.foo?.name = side()
			assert.Eq("v", tbl.foo.name)
			assert.Eq(1, calls)

			local a
			a, missing?.name = side(), side()
			assert.Eq("v", a)
			assert.Eq(2, calls)
		end)

		it("breaks chain per link", function()
			local missing = nil
			assert.Error(function()
				return missing?.b.c
			end, "attempt to index")
		end)

		it("method", function()
			local obj = {
				name = "bob",
				greet = function(self, greeting)
					return greeting .. " " .. self.name, "second"
				end,
			}
			local missing = nil
			local evaluated = false
			local function sideEffect()
				evaluated = true
				return "hi"
			end

			assert.Eq("hi bob", obj?.:greet("hi"))
			assert.Eq("hi bob", obj:greet?.("hi"))
			assert.Eq("hi bob", obj?.:greet?.("hi"))
			assert.Nil(missing?.:greet(sideEffect()))
			assert.Nil(obj:missing?.(sideEffect()))
			assert.Eq(false, evaluated)

			local a, b = missing?.:greet("hi")
			assert.Nil(a)
			assert.Nil(b)
			local c, d = obj?.:greet("hi")
			assert.Eq("hi bob", c)
			assert.Eq("second", d)
			assert.Eq(0, select("#", missing?.:greet("hi")))

			assert.Error(function()
				return obj:missing("hi")
			end, "attempt to call")
		end)

		it("call", function()
			local fn = function(x)
				return x + 1
			end
			local missing = nil
			local function tail(f)
				return f?.(1)
			end

			assert.Eq(2, fn?.(1))
			assert.Nil(missing?.(1))
			assert.Eq(2, tail(fn))
			assert.Nil(tail(nil))
		end)
	end)

	describe("ternary", function()
		it("ok", function()
			local yes, no, nothing = "yes", "no", nil
			assert.Eq("yes", true ? "yes" : "no")
			assert.Eq("no", false ? "yes" : "no")
			assert.Eq("yes", 0 ? yes : no)
			assert.Eq("no", nothing ? yes : no)
			assert.Eq("a", 1 + 1 == 2 ? "a" : "b")
			assert.Eq(3, nil ? 1 : false ? 2 : 3)
			assert.Eq(2, true ? false ? 1 : 2 : 3)
			assert.Eq(11, 1 + (true ? 10 : 20))
		end)

		it("only evaluates taken branch", function()
			local calls = 0
			local function side()
				calls += 1
				return calls
			end
			assert.Eq(1, true ? side() : side())
			assert.Eq(2, false ? side() : side())
			assert.Eq(2, calls)
		end)

		it("suffixed branches", function()
			local obj = {
				n = 7,
				get = function(self)
					return self.n
				end,
			}
			assert.Eq(7, true ? obj.n : 0)
			assert.Eq(7, true ? obj["n"] : 0)
			assert.Eq(7, true ? obj.get(obj) : 0)
			assert.Eq(7, true ? (obj:get()) : 0)
			assert.Eq(7, true ? obj?.:get() : 0)
			assert.Eq(7, false ? 0 : obj:get())
			assert.Eq(7, (true ? function() return obj:get() end : 0)())
			assert.Eq(7, (true ? { obj:get() } : {})[1])
			assert.Eq(7, true ? false ? 9 : 7 : 6)
		end)

		it("method call in true branch needs parens", function()
			local fn, err = load("local obj = {} return true ? obj:get() : 0")
			assert.Nil(fn)
			assert.Eq(true, err ~= nil)
		end)

		it("missing colon is parse error", function()
			local fn, err = load("return true ? 1 2")
			assert.Nil(fn)
			assert.Eq(true, err:find("expected") ~= nil)
		end)
	end)

	describe("compound assing", function()
		local function multi()
			return "first", nil
		end

		it("multi assign non local", function()
			local tbl = {}
			tbl.a, tbl.b = multi()
			assert.Eq("first", tbl.a)
			assert.Nil(tbl.b)

			globalA, globalB = multi()
			assert.Eq("first", globalA)
			assert.Nil(globalB)
			globalA, globalB = nil, nil

			local x, y, z = 1, 2, 3
			x, y, z = 9
			assert.Eq(9, x)
			assert.Nil(y)
			assert.Nil(z)
		end)

		it("arithmetic", function()
			local x = 10
			x += 5
			assert.Eq(15, x)
			x -= 3
			assert.Eq(12, x)
			x *= 2
			assert.Eq(24, x)
			x /= 4
			assert.Eq(6.0, x)
			x %= 4
			assert.Eq(2.0, x)
			x ~= 4
			assert.Eq(6, x)

			local s = "10"
			s += 1
			assert.Eq(11, s)
		end)

		it("bitwise", function()
			local x = 12
			x &= 10
			assert.Eq(8, x)
			x |= 3
			assert.Eq(11, x)

			local neg = -16
			neg ~>>= 2
			assert.Eq(-4, neg)

			local shift = 1
			shift <<= 4
			assert.Eq(16, shift)
			shift >>= 2
			assert.Eq(4, shift)

			local logical = -16
			logical >>= 60
			assert.Eq(15, logical)
		end)

		it("concat", function()
			local s = "a"
			s ..= "b"
			assert.Eq("ab", s)
			s ..= 1
			assert.Eq("ab1", s)

			local tbl = { name = "bob" }
			tbl.name ..= "by"
			assert.Eq("bobby", tbl.name)

			local x, y = "x", "y"
			x, y ..= "1", "2"
			assert.Eq("x1", x)
			assert.Eq("y2", y)

			assert.Error(function()
				local n = nil
				n ..= "a"
			end, "attempt to concatenate")
		end)

		it("rhs is grouped", function()
			local x = 2
			x *= 1 + 2
			assert.Eq(6, x)
			local y = 10
			y -= 2 - 1
			assert.Eq(9, y)
		end)

		it("targets", function()
			local tbl = { n = 1, nested = { n = 1 } }
			tbl.n += 1
			tbl["n"] *= 3
			tbl.nested.n -= 1
			assert.Eq(6, tbl.n)
			assert.Eq(0, tbl.nested.n)

			compoundGlobal = 1
			compoundGlobal += 1
			assert.Eq(2, compoundGlobal)
			compoundGlobal = nil

			local up = 1
			local function bump()
				up += 1
			end
			bump()
			bump()
			assert.Eq(3, up)
		end)

		it("target evaluated once", function()
			local keyCalls, tblCalls = 0, 0
			local tbl = { 1, inner = { n = 1 } }
			local function key()
				keyCalls += 1
				return 1
			end
			local function getTbl()
				tblCalls += 1
				return tbl
			end

			tbl[key()] += 5
			assert.Eq(6, tbl[1])
			assert.Eq(1, keyCalls)

			getTbl().inner.n += 1
			assert.Eq(2, tbl.inner.n)
			assert.Eq(1, tblCalls)

			getTbl()[key()] ..= "x"
			assert.Eq("6x", tbl[1])
			assert.Eq(2, tblCalls)
			assert.Eq(2, keyCalls)

			tbl[1] = 10
			local a = 1
			a, tbl[key()] += 1, 5
			assert.Eq(2, a)
			assert.Eq(15, tbl[1])
			assert.Eq(3, keyCalls)
		end)

		it("target read before rhs", function()
			local tbl, other = { 1, 1 }, { 1 }
			local i = 1
			local function moveKey()
				i = 2
				return 10
			end
			tbl[i] += moveKey()
			assert.Eq(11, tbl[1])
			assert.Eq(1, tbl[2])

			local cur = tbl
			local function swapTable()
				cur = other
				return 5
			end
			cur[1] += swapTable()
			assert.Eq(16, tbl[1])
			assert.Eq(1, other[1])
		end)

		it("multi", function()
			local a, b = 1, 2
			a, b += 10, 20
			assert.Eq(11, a)
			assert.Eq(22, b)

			local function two()
				return 3, 4
			end
			a, b += two(), 1
			assert.Eq(14, a)
			assert.Eq(23, b)
		end)

		it("too few values", function()
			local fn, err = load("local a, b = 1, 2 local function f() return 1, 2 end a, b += f()")
			assert.Nil(fn)
			assert.Eq(true, err:find("compound assignment needs one value per target") ~= nil)

			fn, err = load("local a, b = 1, 2 a, b += 1")
			assert.Nil(fn)
			assert.Eq(true, err:find("compound assignment needs one value per target") ~= nil)
		end)

		it("safe navigation", function()
			local tbl = { n = 1, nested = { n = 1 } }
			local missing = nil
			local evaluated = false
			local function side()
				evaluated = true
				return 1
			end

			tbl?.n += 1
			tbl?.nested?.n += 2
			assert.Eq(2, tbl.n)
			assert.Eq(3, tbl.nested.n)

			missing?.n += side()
			tbl?.absent?.n += side()
			assert.Nil(missing)
			assert.Nil(tbl.absent)
			assert.Eq(false, evaluated)

			local a = 1
			a, missing?.n += 1, side()
			assert.Eq(2, a)
			assert.Eq(false, evaluated)

			assert.Error(function()
				missing?.a.b += 1
			end, "attempt to index")
		end)

		it("metamethod", function()
			local mt = {
				__add = function(lhs, rhs)
					return lhs.v + rhs
				end,
			}
			local obj = setmetatable({ v = 5 }, mt)
			obj += 2
			assert.Eq(7, obj)
		end)

		it("nil errors", function()
			assert.Error(function()
				local x = nil
				x += 1
			end, "attempt to perform arithmetic")
		end)
	end)
end)
