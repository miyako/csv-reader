// Generic RFC 4180 reader. Host: cs.CSVReader.Reader.new().readFile($file)
property _cli : cs._CLI

Class constructor($target : Text)
	If (($target="") & Is Windows)
		$target:="Windows-x64"
	End if
	This._cli:=cs._CLI.new("csv-reader"; $target)

Function version()->$result : Object
	$result:=This._decode(This._cli.execute(New collection("--version")); "version")

Function readFile($file : 4D.File; $options : Object)->$result : Object
	var $arguments : Object
	If ($file=Null)
		return This._argumentError("A File is required")
	End if
	$arguments:=This._arguments($options)
	If (Not($arguments.ok))
		return $arguments
	End if
	$arguments.list.unshift("read"; "--input"; $file)
	$result:=This._decode(This._cli.execute($arguments.list); "rows")

Function readText($text : Text; $options : Object)->$result : Object
	// The process adapter closes stdin, so Text goes through a temporary file.
	var $file : 4D.File
	$file:=Folder(Temporary folder; fk platform path).file("csv-"+Generate UUID+".csv")
	$file.setText($text; "UTF-8"; Document unchanged)  // keep line breaks as they are
	$result:=This.readFile($file; $options)
	$file.delete()

Function toObjects($value : Object)->$objects : Collection
	// One object per row, one property per column. Null cells stay Null.
	var $row : Collection
	var $object : Object
	var $i : Integer
	$objects:=New collection
	For each ($row; $value.rows)
		$object:=New object
		For ($i; 0; $value.keys.length-1)
			$object[$value.keys[$i]]:=$row[$i]
		End for
		$objects.push($object)
	End for each

Function _argumentError($message : Text)->$result : Object
	$result:=New object("ok"; False; "error"; New object("code"; "invalid_argument"; "message"; $message))

Function _arguments($options : Object)->$result : Object
	var $list : Collection
	var $key; $name : Text
	var $value; $item : Variant
	$list:=New collection
	If ($options=Null)
		return New object("ok"; True; "list"; $list)
	End if
	For each ($key; OB Keys($options))
		$value:=$options[$key]
		Case of
			: (($key="delimiter") | ($key="encoding") | ($key="null"))
				If (Value type($value)#Is text)
					return This._argumentError($key+" must be Text")
				End if
				$list.push("--"+$key; $value)
			: (($key="skipLines") | ($key="maxBytes"))
				If ((Value type($value)#Is real) & (Value type($value)#Is longint))
					return This._argumentError($key+" must be a Number")
				End if
				$name:=Choose($key="skipLines"; "--skip-lines"; "--max-bytes")
				$list.push($name; String($value))
			: (($key="noHeader") | ($key="keepRagged") | ($key="lenient"))
				If (Value type($value)#Is boolean)
					return This._argumentError($key+" must be Boolean")
				End if
				If ($value)
					$name:=Choose($key="noHeader"; "--no-header"; Choose($key="keepRagged"; "--keep-ragged"; "--lenient"))
					$list.push($name)
				End if
			: ($key="require")
				If (Value type($value)#Is collection)
					return This._argumentError("require must be a Collection of Text")
				End if
				For each ($item; $value)
					If (Value type($item)#Is text)
						return This._argumentError("require must be a Collection of Text")
					End if
					$list.push("--require"; $item)
				End for each
			Else
				return This._argumentError("Unknown option: "+$key)
		End case
	End for each
	$result:=New object("ok"; True; "list"; $list)

Function _parse($json : Text)->$value : Variant
	// Cells such as 2026-01-05 must stay Text, so ISO dates are not turned into Date values.
	var $dates : Integer
	var $previous : Text
	var CLI_LastErrors : Collection
	$dates:=Get database parameter(Dates inside objects)
	SET DATABASE PARAMETER(Dates inside objects; String type without time zone)
	$previous:=Method called on error(ek local)
	CLI_LastErrors:=Null
	ON ERR CALL("_CaptureError"; ek local)
	$value:=JSON Parse($json)
	ON ERR CALL($previous; ek local)
	SET DATABASE PARAMETER(Dates inside objects; $dates)
	If (CLI_LastErrors#Null)
		$value:=Null
	End if
	CLI_LastErrors:=Null

Function _decode($result : Object; $field : Text)->$decoded : Object
	var $payload : Variant
	If (Not($result.ok))
		// Parser failures arrive as one JSON line on stderr: code, message, line.
		If ($result.error.code="cli_error")
			$payload:=This._parse($result.stderr)
			If (Value type($payload)=Is object)
				If (Value type($payload.error)=Is object)
					$result.error:=$payload.error
				End if
			End if
		End if
		return $result
	End if
	$payload:=This._parse($result.stdout)
	If (Value type($payload)#Is object)
		return This._protocolError($result; "CLI response must be a JSON object")
	End if
	If ((Value type($payload.protocol)#Is real) & (Value type($payload.protocol)#Is longint))
		return This._protocolError($result; "Unsupported CLI protocol version")
	End if
	If (($payload.protocol#1) | (Value type($payload[$field])=Is undefined))
		return This._protocolError($result; "Unsupported CLI protocol version")
	End if
	$result.value:=$payload
	$decoded:=$result

Function _protocolError($result : Object; $message : Text)->$decoded : Object
	$result.ok:=False
	$result.error:=New object("code"; "invalid_protocol"; "message"; $message)
	$decoded:=$result
