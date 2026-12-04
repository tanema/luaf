function say(tmpl, ...data)
	print(#data)
	print(tmpl, table.unpack(data))
end

say("hello", "world")
