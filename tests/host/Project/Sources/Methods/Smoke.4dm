//%attributes = {"invisible":true}
var $ignored : Integer
var $parameter; $name; $target : Text
var $folderPath : Text
var $request; $result; $report : Object
var $tool : cs.CSVReader.Reader
var $requestFile; $statusFile : 4D.File
var $renamedExecutable : 4D.File
var $cases : Collection
var $invalid : Variant
var HOST_StatusFile : 4D.File
var HOST_Phase : Text
var HOST_PreviousHandler : Text
$ignored:=Get database parameter(User param value; $parameter)
If (Is Windows)
	$requestFile:=File($parameter; fk platform path)
Else
	$requestFile:=File($parameter; fk posix path)
End if
$request:=JSON Parse($requestFile.getText())
If (Is Windows)
	$statusFile:=File($request.status; fk platform path)
Else
	$statusFile:=File($request.status; fk posix path)
End if
$statusFile.setText("{\"success\":false,\"phase\":\"starting\"}")
HOST_StatusFile:=$statusFile
HOST_Phase:="constructor"
HOST_PreviousHandler:=Method called on error(ek local)
ON ERR CALL("Host_error"; ek local)
$target:="macOS-universal"
If (Is Windows)
	$target:="Windows-x64"
End if
$tool:=cs.CSVReader.Reader.new($target)
// The same five inputs as tests/host/contract.json
$cases:=New collection
$cases.push("name,note\n\"Doe, Jane\",x\n")
$cases.push("a,b\n\"say \"\"hi\"\"\",2\n")
$cases.push("a,b\r\n\"line1\r\nline2\",x\r\n")
$cases.push("id;名前\n1;\"東京;大阪\"\n")
$cases.push("day,id\n2026-01-05,007\n")
$report:=New object("success"; True; "finished"; False; "cases"; New collection)
$report.compiled:=$tool._cli.compiled
HOST_Phase:="renamed executable"
If (Is Windows)
	$renamedExecutable:=File($request.executable; fk platform path)
Else
	$renamedExecutable:=File($request.executable; fk posix path)
End if
$report.renamedExecutable:=cs.CSVReader._Process.new().execute($renamedExecutable; New collection("--version"))
If (Not($report.renamedExecutable.ok))
	$report.success:=False
End if
HOST_Phase:="feature cases"
If ($request.expectCompiled#$report.compiled)
	$report.success:=False
End if
For each ($name; $cases)
	$result:=$tool.readText($name)
	$report.cases.push($result)
	If (Not($result.ok))
		$report.success:=False
	End if
End for each
$result:=$tool.readText("a\n\"x\n")
$report.invalid:=$result
If ($result.ok | ($result.exitCode#4))
	$report.success:=False
End if
$result:=$tool.version()
$report.version:=$result
If (Not($result.ok))
	$report.success:=False
Else
	If ($result.value.version#"21.0.2")
		$report.success:=False
	End if
End if
HOST_Phase:="missing executable"
$result:=cs.CSVReader._CLI.new("missing-cli"; $target).execute(New collection("--version"))
$report.missing:=$result
If ($result.error.code#"missing_executable")
	$report.success:=False
End if
$result:=cs.CSVReader.Reader.new("unsupported-arm-target").version()
$report.unsupported:=$result
If ($result.error.code#"unsupported_architecture")
	$report.success:=False
End if
HOST_Phase:="launch failure"
$result:=cs.CSVReader._Process.new().execute($requestFile; New collection)
$report.launch:=$result
If ($result.error.code#"launch_failed")
	$report.success:=False
End if
HOST_Phase:="malformed protocol"
$result:=$tool._decode(New object("ok"; True; "stdout"; "not json"; "stderr"; ""; "exitCode"; 0); "message")
$report.protocol:=$result
If ($result.error.code#"invalid_protocol")
	$report.success:=False
End if
$report.protocolTypes:=New collection
For each ($name; New collection("{\"protocol\":true,\"message\":\"invalid\"}"; "{\"protocol\":false,\"message\":\"invalid\"}"))
	$result:=$tool._decode(New object("ok"; True; "stdout"; $name; "stderr"; ""; "exitCode"; 0); "message")
	$report.protocolTypes.push($result)
	If ($result.ok | ($result.error.code#"invalid_protocol"))
		$report.success:=False
	End if
End for each
$result:=$tool._decode(New object("ok"; True; "stdout"; "{\"protocol\":null,\"message\":\"invalid\"}"; "stderr"; ""; "exitCode"; 0); "message")
$report.protocolNull:=$result
If ($result.ok | ($result.error.code#"invalid_protocol"))
	$report.success:=False
End if
$report.protocolScalars:=New collection
For each ($name; New collection("true"; "false"; "null"; "1"; "[]"))
	$result:=$tool._decode(New object("ok"; True; "stdout"; $name; "stderr"; ""; "exitCode"; 0); "message")
	$report.protocolScalars.push($result)
	If ($result.ok | ($result.error.code#"invalid_protocol"))
		$report.success:=False
	End if
End for each
HOST_Phase:="File argument"
$result:=cs.CSVReader._CLI.new("csv-reader"; $target).execute(New collection("read"; "--input"; $requestFile; "--no-header"; "--lenient"; "--keep-ragged"))
$report.fileArgument:=$result
If (Not($result.ok))
	$report.success:=False
End if
$report.rejectedArguments:=New collection
HOST_Phase:="scalar arguments"
For each ($invalid; New collection(123; 1.25; True; False; Null; Current date; Current time; New collection; New object))
	$result:=cs.CSVReader._Process.new().execute($requestFile; New collection($invalid))
	$report.rejectedArguments.push(New object("type"; Value type($invalid); "result"; $result))
	If ($result.ok | ($result.error.code#"invalid_argument"))
		$report.success:=False
	End if
End for each
$report.rejectedNul:=New collection
HOST_Phase:="NUL arguments"
For each ($name; New collection(Char(0)+"prefix"; "middle"+Char(0)+"suffix"; "trailing"+Char(0)))
	$result:=cs.CSVReader._Process.new().execute($requestFile; New collection($name))
	$report.rejectedNul.push($result)
	If ($result.ok | ($result.error.code#"invalid_argument"))
		$report.success:=False
	End if
End for each
$report.missingFile:=cs.CSVReader._Process.new().execute(Null; New collection)
$report.missingArguments:=cs.CSVReader._Process.new().execute($requestFile; Null)
If ($report.missingFile.ok | ($report.missingFile.error.code#"invalid_argument"))
	$report.success:=False
End if
If ($report.missingArguments.ok | ($report.missingArguments.error.code#"invalid_argument"))
	$report.success:=False
End if
HOST_Phase:="Folder argument"
// A Folder is not readable input; pass it as a value to check its expansion.
$report.folderArgument:=cs.CSVReader._CLI.new("csv-reader"; $target).execute(New collection("read"; "--input"; $requestFile; "--no-header"; "--lenient"; "--keep-ragged"; "--null"; $requestFile.parent))
If (Not($report.folderArgument.ok))
	$report.success:=False
End if
HOST_Phase:="eBay report"
var $sample : 4D.File
var $sale : Object
$sample:=Folder(Temporary folder; fk platform path).file("ebay-"+Generate UUID+".csv")
$sample.setText("--,--\nNotes, with a 5\" stray quote\n\nTransaction creation date,Type,Order number,Quantity,Net amount,Payout date,Item title\n\"Jun 23, 2026\",Order,01-2,2,\"1,234.50\",3 Jul 2026,\"Lamp, 12\"\" brass\"\nJun-23,Payout,--,--,-5,--,--\n"; "UTF-8"; Document unchanged)
$result:=cs.CSVReader.EBayReport.new($target).read($sample)
$sample.delete()
$report.ebayOk:=False
If ($result.ok)
	If ($result.value.transactions.length=2)
		$sale:=$result.value.transactions[0]
		$report.ebayOk:=($sale["Transaction creation date"]=!2026-06-23!) && ($sale["Payout date"]=!2026-07-03!) && ($sale["Net amount"]=1234.5) && ($sale.Quantity=2) && ($sale["Order number"]="01-2") && ($sale["Item title"]="Lamp, 12\" brass") && ($result.value.transactions[1].Quantity=Null) && ($result.value.warnings.length=1)
	End if
End if
$report.finished:=True
ON ERR CALL(HOST_PreviousHandler; ek local)
$statusFile.setText(JSON Stringify($report))
HOST_StatusFile:=Null
HOST_Phase:=""
HOST_PreviousHandler:=""
QUIT 4D
