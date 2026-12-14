describe("repl", function()
	local repl = __LUAF__BuiltinSupport__.repl

	local function silenced(fn)
		local stderr, print = io.stderr, print
		io.stderr = { write = function() end }
		_G.print = function() end
		local ok, err = pcall(fn)
		io.stderr, _G.print = stderr, print
		if not ok then error(err, 0) end
	end

	it("incomplete input ends with eof", function()
		local cases = { "if true then", "x = ", "return 1 +", "foo(", "local s = [[a", "function f()" }
		for _, src in ipairs(cases) do
			local f, err = load(src, "=REPL", "t")
			assert.Nil(f, src)
			assert.Eq("<eof>", err:sub(-5), src)
		end
	end)

	it("complete statement runs", function()
		repl._buffer = ""
		repl:handleline("__replTestValue = 42")
		assert.Eq(42, __replTestValue)
		assert.Eq("", repl._buffer)
		__replTestValue = nil
	end)

	it("multiline statement buffers", function()
		repl._buffer = ""
		repl:handleline("if true then")
		assert.Eq("if true then\n", repl._buffer)
		repl:handleline("__replTestValue = 'multi'")
		assert.Eq("if true then\n__replTestValue = 'multi'\n", repl._buffer)
		repl:handleline("end")
		assert.Eq("multi", __replTestValue)
		assert.Eq("", repl._buffer)
		__replTestValue = nil
	end)

	it("syntax error clears buffer", function()
		repl._buffer = "if true then\n"
		silenced(function() repl:handleline("= bad") end)
		assert.Eq("", repl._buffer)
	end)

	it("runtime error does not raise", function()
		repl._buffer = ""
		assert.NoError(function()
			silenced(function() repl:handleline("error('boom')") end)
		end)
		assert.Eq("", repl._buffer)
	end)
end)
