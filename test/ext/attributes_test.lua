describe("extended attributes", function()
	local function func2close(f)
		return setmetatable({}, { __close = f })
	end

	it("prefix attribute", function()
		local <const> a, b = 1, 2
		assert.Eq(3, a + b)
		assert.SyntaxError("local <const> a, b = 1, 2; b = 3", "attempt to assign to const variable 'b'")
		assert.SyntaxError("local <foo> a = 1", "unknown attribute 'foo'")
		local closed = {}
		do
			local <close> x = func2close(function() closed[#closed + 1] = "x" end)
		end
		assert.Eq({ "x" }, closed)
	end)

	it("name attribute replaces prefix", function()
		local <close> a <const> = 1
		assert.Eq(1, a)
		local <const> b, c <close> = 1, nil
		assert.Eq(1, b)
		assert.SyntaxError("local <const> a, b <close> = 1, nil; b = 2", "attempt to assign to const variable 'b'")
		assert.SyntaxError("local <close> a, b <const> = nil, 1; a = 2", "attempt to assign to const variable 'a'")
	end)

	it("multiple to be closed", function()
		local msg = "multiple to-be-closed variables in local list"
		assert.SyntaxError("local <close> a, b = nil, nil", msg)
		assert.SyntaxError("local a <close>, b <close> = nil, nil", msg)
		assert.SyntaxError("local <close> a, b <close> = nil, nil", msg)
		assert.SyntaxError("const a <close>, b <close> = nil, nil", msg)
	end)
end)
