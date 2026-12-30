// eBay Seller Hub "Transaction report", as a preset over cs.Reader.
property _reader : cs.Reader

Class constructor($target : Text)
	This._reader:=cs.Reader.new($target)

Function read($file : 4D.File; $options : Object)->$result : Object
	// Adds value.transactions (typed) and value.warnings. value.rows stays as read.
	var $settings; $transaction; $converted : Object
	var $key; $name : Text
	var $i : Integer
	// The header is found by name: the notes above it differ by site and date.
	$settings:=New object("require"; New collection("Transaction creation date"; "Type"; "Order number"); "null"; "--")
	If ($options#Null)
		For each ($name; OB Keys($options))
			$settings[$name]:=$options[$name]
		End for each
	End if
	$result:=This._reader.readFile($file; $settings)
	If (Not($result.ok))
		return
	End if
	$result.value.transactions:=This._reader.toObjects($result.value)
	$result.value.warnings:=New collection
	For ($i; 0; $result.value.transactions.length-1)
		$transaction:=$result.value.transactions[$i]
		For each ($key; $result.value.keys)
			If (Value type($transaction[$key])=Is text)
				$converted:=This._convert($key; $transaction[$key])
				If ($converted.ok)
					$transaction[$key]:=$converted.value
				Else
					// Left as Text, and reported: never silently zero.
					$result.value.warnings.push(New object("line"; $result.value.lines[$i]; "column"; $key; "text"; $transaction[$key]))
				End if
			End if
		End for each
	End for

Function _convert($column : Text; $text : Text)->$result : Object
	Case of
		: (Match regex("(?i).* date$"; $column))
			return This._date($text)
		: (Match regex("(?i)(.*amount|.*subtotal|.* fee|final value fee.*|(shipping|postage) and .*|.* tax|quantity|exchange rate|charity donation)$"; $column))
			return This._number($text)
		Else
			return New object("ok"; True; "value"; $text)  // identifiers stay Text
	End case

Function _number($text : Text)->$result : Object
	// Point decimal, optional comma thousands: the US and UK layouts.
	If (Not(Match regex("^[+-]?([0-9]{1,3}(,[0-9]{3})+|[0-9]+)([.][0-9]+)?$"; $text)))
		return New object("ok"; False)
	End if
	$result:=New object("ok"; True; "value"; Num(Replace string($text; ","; ""); "."))

Function _date($text : Text)->$result : Object
	// "Jun 23, 2026" or "3 Jun 2026". Numeric dates are ambiguous and stay Text.
	var $day; $month; $year : Text
	var $index : Integer
	ARRAY LONGINT($at; 0)
	ARRAY LONGINT($size; 0)
	Case of
		: (Match regex("^([A-Za-z]{3})[A-Za-z]*[. -]+([0-9]{1,2})[, -]+([0-9]{4})$"; $text; 1; $at; $size))
			$month:=Substring($text; $at{1}; $size{1})
			$day:=Substring($text; $at{2}; $size{2})
			$year:=Substring($text; $at{3}; $size{3})
		: (Match regex("^([0-9]{1,2})[. -]+([A-Za-z]{3})[A-Za-z]*[. -]+([0-9]{4})$"; $text; 1; $at; $size))
			$day:=Substring($text; $at{1}; $size{1})
			$month:=Substring($text; $at{2}; $size{2})
			$year:=Substring($text; $at{3}; $size{3})
		Else
			return New object("ok"; False)
	End case
	$index:=New collection("jan"; "feb"; "mar"; "apr"; "may"; "jun"; "jul"; "aug"; "sep"; "oct"; "nov"; "dec").indexOf(Lowercase($month))
	If ($index<0)
		return New object("ok"; False)
	End if
	$result:=New object("ok"; True; "value"; Add to date(!00-00-00!; Num($year); $index+1; Num($day)))
