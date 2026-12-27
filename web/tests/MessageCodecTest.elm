module MessageCodecTest exposing (suite)

import Backlog
import Bead
import Board
import Browser.Events
import Expect
import Fixtures
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Outbox
import Piece
import RichText
import Sync
import Test exposing (Test, describe, test)
import Time


suite : Test
suite =
    describe "encodeMsg and msgDecoder"
        [ describe "round trip every recorded message"
            (List.map roundTrip
                [ ( "Started", Main.Started )
                , ( "BoardLoaded Ok", Main.BoardLoaded Nothing (Ok Fixtures.board) )
                , ( "BoardLoaded Ok with a tag", Main.BoardLoaded (Just "\"a1b2c3d4e5f60718\"") (Ok Fixtures.board) )
                , ( "BoardLoaded Ok with a card holding trees", Main.BoardLoaded Nothing (Ok richBoard) )
                , ( "BoardChanged", Main.BoardChanged Nothing Fixtures.board )
                , ( "BoardChanged with a tag", Main.BoardChanged (Just "\"a1b2c3d4e5f60718\"") Fixtures.board )
                , ( "BoardChanged with a card holding trees", Main.BoardChanged Nothing richBoard )
                , ( "BoardChanged with no card", Main.BoardChanged Nothing { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 7, home = "", running = [], prefixes = [ "dk" ], units = [], sessions = [] } )
                , ( "BoardUnchanged", Main.BoardUnchanged )
                , ( "GlideMeasured with an offset", Main.GlideMeasured "c2" (Just 412) )
                , ( "GlideMeasured with the card in view", Main.GlideMeasured "c2" Nothing )
                , ( "BoardLoaded Err", Main.BoardLoaded Nothing (Err Http.NetworkError) )
                , ( "AnswerPressed", Main.AnswerPressed "c1" "8080" )
                , ( "LaterPressed", Main.LaterPressed "c1" )
                , ( "TypedChanged", Main.TypedChanged "c1" "maybe 80" )
                , ( "TypedUsed", Main.TypedUsed "c1" )
                , ( "TypedKeyed", Main.TypedKeyed "c1" )
                , ( "SendPressed", Main.SendPressed "s1" )
                , ( "ClosePressed", Main.ClosePressed "s1" )
                , ( "SuccessorPressed", Main.SuccessorPressed "s2" )
                , ( "Tick", Main.Tick (Time.millisToPosix 1234567) )
                , ( "ClockRead", Main.ClockRead 60 )
                , ( "ClockRead west of UTC", Main.ClockRead -300 )
                , ( "ReplyTimed", Main.ReplyTimed (Time.millisToPosix 1234567) )
                , ( "DetailToggled open", Main.DetailToggled "c1" "Today" True )
                , ( "DetailToggled closed", Main.DetailToggled "c1" "Today" False )
                , ( "BriefingToggled open", Main.BriefingToggled "s1" "shop-42" True )
                , ( "BriefingToggled closed", Main.BriefingToggled "s1" "shop-42" False )
                , ( "WaitingToggled open", Main.WaitingToggled "s1" True )
                , ( "WaitingToggled closed", Main.WaitingToggled "s1" False )
                , ( "UnitToggled", Main.UnitToggled "docket" "dk-9" )
                , ( "ProjectToggled", Main.ProjectToggled "docket" )
                , ( "WorkSessionPressed", Main.WorkSessionPressed "alpha" "S1" )
                , ( "BacklogProjectToggled", Main.BacklogProjectToggled "/w/alpha" )
                , ( "BacklogLabelsTyped", Main.BacklogLabelsTyped " area mail" )
                , ( "RenamePressed", Main.RenamePressed "s1" "shop" )
                , ( "RenameTyped", Main.RenameTyped "Beads order" )
                , ( "RenameSubmitted", Main.RenameSubmitted )
                , ( "RenameCancelled", Main.RenameCancelled )
                , ( "MessagePressed", Main.MessagePressed "s1" "shop" )
                , ( "MessageTyped", Main.MessageTyped "s1" "go\non" )
                , ( "MessageSubmitted", Main.MessageSubmitted "s1" )
                , ( "MessageCancelled", Main.MessageCancelled "s1" )
                , ( "MessagesDismissed", Main.MessagesDismissed "s1" )
                , ( "RefusedMessageDismissed", Main.RefusedMessageDismissed "page-1:1" )
                , ( "ReportOpened", Main.ReportOpened )
                , ( "ReportClosed", Main.ReportClosed )
                , ( "ReportTyped", Main.ReportTyped "too small" )
                , ( "ShiftPressed", Main.ShiftPressed "c1" )
                , ( "ShiftReleased", Main.ShiftReleased "report" )
                , ( "ReportFilesPicked with no files", Main.ReportFilesPicked [] )
                , ( "ReportSubmitted", Main.ReportSubmitted )
                , ( "ReportScrolled", Main.ReportScrolled { x = 1.5, y = 20 } )
                , ( "ReportReplied Filed", Main.ReportReplied "page-1:r1" (Outbox.Filed "r25") )
                , ( "ReportReplied Refused", Main.ReportReplied "page-1:r2" (Outbox.Refused "attachments over 32 MiB") )
                , ( "ReportReplied Failed", Main.ReportReplied "page-1:r3" Outbox.Failed )
                , ( "ReportReplied Conflicted", Main.ReportReplied "page-1:r4" (Outbox.Conflicted "page names thread c2 that docket does not have") )
                , ( "BeadTicked", Main.BeadTicked { project = "/w/alpha", id = "al-1" } )
                , ( "SelectionStartPressed", Main.SelectionStartPressed )
                , ( "ReportsListed", Main.ReportsListed [ { id = "page-1:r1", text = "slow on bus", files = [ "shot.png" ] } ] )
                , ( "ReportRead Gone", Main.ReportRead "page-1:r1" Outbox.Gone )
                , ( "ReportRead Unread", Main.ReportRead "page-1:r1" Outbox.Unread )
                , ( "ReportPutBack", Main.ReportPutBack "page-1:r1" )
                , ( "ReportDiscarded", Main.ReportDiscarded "page-1:r1" )
                , ( "ReportLoaded Ok", Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Nothing }) )
                , ( "ReportLoaded Err", Main.ReportLoaded (Err "No report r1") )
                , ( "CardFocused", Main.CardFocused "c2" )
                , ( "CardMoved", Main.CardMoved "c2" )
                , ( "OptionKeyed", Main.OptionKeyed "c1" "9090" )
                , ( "ParkKeyed", Main.ParkKeyed "c1" )
                , ( "UndoKeyed", Main.UndoKeyed )
                , ( "SendKeyed", Main.SendKeyed "s1" )
                , ( "ChangeReplied Landed", Main.ChangeReplied "page-1:1" (Sync.Landed 4) )
                , ( "ChangeReplied Refused", Main.ChangeReplied "page-1:2" (Sync.Refused "thread c1 was withdrawn") )
                , ( "ChangeReplied Failed", Main.ChangeReplied "page-1:3" Sync.Failed )
                , ( "RetryTicked", Main.RetryTicked )
                , ( "DetailsKeyed", Main.DetailsKeyed "c1" )
                , ( "OptionDetailsKeyed", Main.OptionDetailsKeyed "c1" "7070" )
                , ( "TypeKeyed", Main.TypeKeyed "c1" )
                , ( "ChipPressed", Main.ChipPressed "c1" )
                , ( "TypingLeft", Main.TypingLeft "c1" )
                , ( "FieldFocused", Main.FieldFocused "c1" )
                , ( "FieldBlurred", Main.FieldBlurred "c1" )
                , ( "BeadOpened", Main.BeadOpened "bl-3.1" "/work/blog" )
                , ( "BeadLoaded Ok with every field", Main.BeadLoaded "sh-12" (Ok fullBead) )
                , ( "BeadLoaded Ok with only a title and status", Main.BeadLoaded "sh-12" (Ok { fullBead | description = Nothing, design = Nothing, acceptanceCriteria = Nothing, notes = Nothing, labels = [] }) )
                , ( "BeadLoaded Err", Main.BeadLoaded "sh-99" (Err "sh-99 was not found in /work/shop") )
                , ( "EarlierPressed", Main.EarlierPressed "c2" "c1" )
                , ( "EarlierLoaded Ok", Main.EarlierLoaded "c2" (Ok earlierCard) )
                , ( "EarlierLoaded Err", Main.EarlierLoaded "c2" (Err "thread c1 is no longer in docket's log files") )
                , ( "BeadHovered", Main.BeadHovered "sh-12" "/work/shop" { left = 110.5, bottom = 236 } )
                , ( "BeadHoverEnded", Main.BeadHoverEnded )
                , ( "BeadTitled Ok", Main.BeadTitled "sh-12" (Ok fullBead) )
                , ( "BeadTitled Err", Main.BeadTitled "sh-99" (Err "sh-99 was not found in /work/shop") )
                , ( "BeadClosed", Main.BeadClosed )
                , ( "FileOpened", Main.FileOpened "s1" "web/cart.go" Nothing )
                , ( "FileOpened at a line", Main.FileOpened "s1" "web/cart.go" (Just 3) )
                , ( "FileLoaded Ok", Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "package cart\n\n// Carts.\n")) )
                , ( "FileLoaded Ok with an image", Main.FileLoaded "s1" "img/shot.png" (Ok (Piece.FileImage "image/png" "iVBORw0KGgo=")) )
                , ( "FileLoaded Err", Main.FileLoaded "s1" "web/gone.go" (Err "web/gone.go was not found in /work/shop") )
                , ( "FileClosed", Main.FileClosed )
                , ( "EscapePressed", Main.EscapePressed )
                , ( "KeyListToggled", Main.KeyListToggled )
                , ( "KeyListClosed", Main.KeyListClosed )
                , ( "LostThreadEscapable", Main.LostThreadEscapable "c1" )
                , ( "LostThreadClosed", Main.LostThreadClosed )
                , ( "PressStarted", Main.PressStarted )
                , ( "PressEnded", Main.PressEnded )
                , ( "BoardLoaded with notifications", Main.BoardLoaded Nothing (Ok notifyingBoard) )
                , ( "NotifyPressed", Main.NotifyPressed )
                , ( "SchedulerPressed to switch it on", Main.SchedulerPressed True )
                , ( "SchedulerPressed to switch it off", Main.SchedulerPressed False )
                , ( "PushFound with a subscription", Main.PushFound (Just { blocked = False, endpoint = Just device.endpoint }) )
                , ( "PushFound blocked with no subscription", Main.PushFound (Just { blocked = True, endpoint = Nothing }) )
                , ( "PushFound with no web push", Main.PushFound Nothing )
                , ( "PushTurnedOn", Main.PushTurnedOn device )
                , ( "PushTurnedOff", Main.PushTurnedOff device )
                , ( "VisibilityChanged to visible", Main.VisibilityChanged Browser.Events.Visible )
                , ( "VisibilityChanged to hidden", Main.VisibilityChanged Browser.Events.Hidden )
                , ( "BacklogTick", Main.BacklogTick (Time.millisToPosix 1234567) )
                , ( "TabOpened the backlog", Main.TabOpened "backlog" )
                , ( "TabOpened the threads", Main.TabOpened "board" )
                , ( "BacklogLoaded Ok", Main.BacklogLoaded backlogRead )
                , ( "BacklogLoaded Err", Main.BacklogLoaded (Err "Cannot reach the server") )
                , ( "StartOpened", Main.StartOpened )
                , ( "StartClosed", Main.StartClosed )
                , ( "ProjectsLoaded Ok", Main.ProjectsLoaded (Ok [ "docket", "shop" ]) )
                , ( "ProjectsLoaded Err", Main.ProjectsLoaded (Err "Cannot reach the server") )
                , ( "StartProjectPicked", Main.StartProjectPicked "docket" )
                , ( "StartModePicked", Main.StartModePicked "auto" )
                , ( "StartPromptTyped", Main.StartPromptTyped "fix the flaky test" )
                , ( "StartSubmitted", Main.StartSubmitted )
                , ( "ReportListToggled", Main.ReportListToggled )
                , ( "ReportListClosed", Main.ReportListClosed )
                , ( "BoardLoaded Ok with reports", Main.BoardLoaded Nothing (Ok reportingBoard) )
                , ( "BacklogLoaded Ok with report beads", Main.BacklogLoaded reportBeadsRead )
                , ( "NoOp", Main.NoOp )
                ]
            )
        , test "a recorded board's reports have at in milliseconds, left out when unknown" <|
            \_ ->
                Main.encodeMsg (Main.BoardLoaded Nothing (Ok reportingBoard))
                    |> Decode.decodeValue (Decode.at [ "board", "reports" ] (Decode.list (Decode.maybe (Decode.field "at" Decode.int))))
                    |> Expect.equal (Ok [ Just 1798296187123, Just 1798291620000, Nothing ])
        , test "a WaitingToggled is recorded with its session and whether it is open" <|
            \_ ->
                Encode.object [ ( "type", Encode.string "WaitingToggled" ), ( "session", Encode.string "s1" ), ( "open", Encode.bool True ) ]
                    |> Decode.decodeValue Main.msgDecoder
                    |> Expect.equal (Ok (Main.WaitingToggled "s1" True))
        , test "a ReportRead Found is recorded without the page or the file objects, keeping the names" <|
            \_ ->
                roundTripped readWithContent
                    |> Expect.equal (Ok (Main.ReportRead "page-1:r1" (Outbox.Found { page = "", refPage = Nothing, files = [ { name = "shot.png", value = Encode.null } ] })))
        , test "a recorded ReportRead holds no page text and no file content" <|
            \_ ->
                Main.encodeMsg readWithContent
                    |> Encode.encode 0
                    |> Expect.all
                        [ String.contains "SNAPSHOT" >> Expect.equal False
                        , String.contains "BYTES" >> Expect.equal False
                        ]
        , test "the history keeps a ReportRead without the page or the file objects" <|
            \_ ->
                Main.update readWithContent Fixtures.fresh
                    |> Tuple.first
                    |> Main.messages
                    |> Expect.equal [ Main.ReportRead "page-1:r1" (Outbox.Found { page = "", refPage = Nothing, files = [ { name = "shot.png", value = Encode.null } ] }) ]
        , describe "a ReportSent recorded before reports were queued decodes to a reply with no id"
            ([ ( "of a success", """{"type":"ReportSent","ok":"r1"}""", Outbox.Filed "r1" )
             , ( "of an error", """{"type":"ReportSent","error":"attachments over 32 MiB"}""", Outbox.Refused "attachments over 32 MiB" )
             ]
                |> List.map
                    (\( name, recorded, reply ) ->
                        test name <|
                            \_ ->
                                Decode.decodeString Main.msgDecoder recorded
                                    |> Expect.equal (Ok (Main.ReportReplied "" reply))
                    )
            )
        , test "an Err HTTP result of BoardLoaded decodes to a network error whatever the error was" <|
            \_ ->
                roundTripped (Main.BoardLoaded Nothing (Err (Http.BadStatus 500)))
                    |> Expect.equal (Ok (Main.BoardLoaded Nothing (Err Http.NetworkError)))
        , test "a BoardLoaded recorded before the tag existed decodes to no tag" <|
            \_ ->
                Encode.object
                    [ ( "type", Encode.string "BoardLoaded" )
                    , ( "board", Board.encode Fixtures.board )
                    ]
                    |> Decode.decodeValue Main.msgDecoder
                    |> Expect.equal (Ok (Main.BoardLoaded Nothing (Ok Fixtures.board)))
        , describe "a recorded BoardLoaded tag that is not a quoted 16 hex digit tag decodes to no tag"
            ([ ( "a star", "*" ), ( "a tag with a newline", "\"a1b2c3d4e5f6071\n\"" ), ( "a tag of upper case hex digits", "\"A1B2C3D4E5F60718\"" ) ]
                |> List.map
                    (\( name, tag ) ->
                        test name <|
                            \_ ->
                                Encode.object
                                    [ ( "type", Encode.string "BoardLoaded" )
                                    , ( "board", Board.encode Fixtures.board )
                                    , ( "tag", Encode.string tag )
                                    ]
                                    |> Decode.decodeValue Main.msgDecoder
                                    |> Expect.equal (Ok (Main.BoardLoaded Nothing (Ok Fixtures.board)))
                    )
            )
        , test "a recorded BoardChanged tag that is not a quoted 16 hex digit tag decodes to no tag" <|
            \_ ->
                Encode.object
                    [ ( "type", Encode.string "BoardChanged" )
                    , ( "board", Board.encode Fixtures.board )
                    , ( "tag", Encode.string "*" )
                    ]
                    |> Decode.decodeValue Main.msgDecoder
                    |> Expect.equal (Ok (Main.BoardChanged Nothing Fixtures.board))
        , test "BeadHovered records its anchor as an object of left and bottom" <|
            \_ ->
                Main.encodeMsg (Main.BeadHovered "sh-12" "/work/shop" { left = 110, bottom = 236 })
                    |> Decode.decodeValue (Decode.field "anchor" (Decode.map2 Tuple.pair (Decode.field "left" Decode.float) (Decode.field "bottom" Decode.float)))
                    |> Expect.equal (Ok ( 110, 236 ))
        , test "BoardUnchanged is tagged by its type alone" <|
            \_ ->
                Main.encodeMsg Main.BoardUnchanged
                    |> Encode.encode 0
                    |> Expect.equal """{"type":"BoardUnchanged"}"""
        , test "Tick keeps its milliseconds" <|
            \_ ->
                roundTripped (Main.Tick (Time.millisToPosix 42))
                    |> Expect.equal (Ok (Main.Tick (Time.millisToPosix 42)))
        , test "the focus messages are tagged with the card's id" <|
            \_ ->
                [ Main.CardFocused "c2", Main.CardMoved "c3", Main.FieldFocused "c1", Main.FieldBlurred "c1", Main.ChipPressed "c2" ]
                    |> List.map (Main.encodeMsg >> Encode.encode 0)
                    |> Expect.equal
                        [ """{"type":"CardFocused","card":"c2"}"""
                        , """{"type":"CardMoved","card":"c3"}"""
                        , """{"type":"FieldFocused","card":"c1"}"""
                        , """{"type":"FieldBlurred","card":"c1"}"""
                        , """{"type":"ChipPressed","card":"c2"}"""
                        ]
        , test "OptionDetailsKeyed is tagged with the card's id and the option's text" <|
            \_ ->
                Main.encodeMsg (Main.OptionDetailsKeyed "c1" "7070")
                    |> Encode.encode 0
                    |> Expect.equal """{"type":"OptionDetailsKeyed","card":"c1","option":"7070"}"""
        , test "a FileLoaded recorded before images existed, with its text as text, decodes to a shown file" <|
            \_ ->
                Decode.decodeString Main.msgDecoder
                    """{"type":"FileLoaded","session":"s1","path":"web/cart.go","text":"package cart\\n"}"""
                    |> Expect.equal (Ok (Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "package cart\n"))))
        , test "a report holding a FileLoaded recorded before images existed and another message decodes whole" <|
            \_ ->
                Decode.decodeString Main.reportDecoder
                    """{"id":"r1","messages":[{"type":"FileLoaded","session":"s1","path":"web/cart.go","text":"package cart"},{"type":"FileClosed"}],"scroll":{"x":0,"y":0}}"""
                    |> Result.map .messages
                    |> Expect.equal
                        (Ok
                            [ Main.FileLoaded "s1" "web/cart.go" (Ok (Piece.FileShown "package cart"))
                            , Main.FileClosed
                            ]
                        )
        , describe "an Undone recorded before Undo joined the queue decodes to NoOp"
            ([ ( "of a card", """{"type":"Undone","card":"c1"}""" ), ( "of an error", """{"type":"Undone","error":"network error"}""" ) ]
                |> List.map
                    (\( name, recorded ) ->
                        test name <|
                            \_ ->
                                Decode.decodeString Main.msgDecoder recorded
                                    |> Expect.equal (Ok Main.NoOp)
                    )
            )
        , describe "an ActionDone recorded before Send joined the queue decodes to NoOp"
            ([ ( "of a success", """{"type":"ActionDone"}""" ), ( "of an error", """{"type":"ActionDone","error":"network error"}""" ) ]
                |> List.map
                    (\( name, recorded ) ->
                        test name <|
                            \_ ->
                                Decode.decodeString Main.msgDecoder recorded
                                    |> Expect.equal (Ok Main.NoOp)
                    )
            )
        , test "GlideMeasured is tagged with its name" <|
            \_ ->
                Main.encodeMsg (Main.GlideMeasured "c2" Nothing)
                    |> Decode.decodeValue (Decode.field "type" Decode.string)
                    |> Expect.equal (Ok "GlideMeasured")
        , test "ShiftPressed and ShiftReleased are tagged with their names and their box" <|
            \_ ->
                [ Main.ShiftPressed "c1", Main.ShiftReleased "report" ]
                    |> List.map (Main.encodeMsg >> Encode.encode 0)
                    |> Expect.equal
                        [ """{"type":"ShiftPressed","box":"c1"}"""
                        , """{"type":"ShiftReleased","box":"report"}"""
                        ]
        , test "a message of an unknown type fails to decode" <|
            \_ ->
                Decode.decodeValue Main.msgDecoder (Encode.object [ ( "type", Encode.string "NoSuchMessage" ) ])
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        ]


readWithContent : Main.Msg
readWithContent =
    Main.ReportRead "page-1:r1"
        (Outbox.Found
            { page = "SNAPSHOT"
            , refPage = Just "SNAPSHOT-REFERENCE"
            , files = [ { name = "shot.png", value = Encode.string "BYTES" } ]
            }
        )


device : { endpoint : String, p256dh : String, auth : String }
device =
    { endpoint = "https://push.example/1", p256dh = "device-key", auth = "device-secret" }


notifyingBoard : Board.Board
notifyingBoard =
    let
        base : Board.Board
        base =
            Fixtures.board
    in
    { base | notifications = Just { key = "public-key", devices = [ device.endpoint ] } }


richBoard : Board.Board
richBoard =
    let
        card : Board.Card
        card =
            Fixtures.cardWithDetail
    in
    { notifications = Nothing
    , reports = []
    , schedulerOn = False
    , schedulerRuns = []
    , feed = []
    , undo = Nothing
    , seq = 1
    , home = ""
    , running = []
    , prefixes = []
    , units = []
    , sessions =
        [ Fixtures.session
            [ { card
                | briefingDoc = [ RichText.Paragraph [ RichText.Strong [ RichText.Text "b" ] ] ]
                , whyDoc = [ RichText.Heading 2 [ RichText.Text "w" ] ]
                , details = [ { title = "Today", body = "x", bodyDoc = [ RichText.Rule ], option = Nothing } ]
              }
            ]
        ]
    }


{-| An earlier card as its reply is read, with trees and a quote of its own.
-}
earlierCard : Board.Card
earlierCard =
    let
        card : Board.Card
        card =
            Fixtures.cardWithDetail
    in
    { card
        | status = Board.Sent
        , kind = "story"
        , briefingDoc = [ RichText.Paragraph [ RichText.Strong [ RichText.Text "b" ] ] ]
        , whyDoc = [ RichText.Heading 2 [ RichText.Text "w" ] ]
        , follows = Just { card = "c0", question = "Which host?", answer = "" }
    }


fullBead : Bead.Bead
fullBead =
    { id = "sh-12"
    , title = "Ship the cart"
    , status = "open"
    , description = Just "Carts are kept a day.\nTwo lines."
    , design = Just "Use a cookie."
    , acceptanceCriteria = Just "Survives a reload."
    , notes = Just "Asked Monday."
    , labels = [ "triage", "area:cart", "ready:dispatch" ]
    }


backlogRead : Result String Backlog.Backlog
backlogRead =
    Decode.decodeString Backlog.decoder
        """{"workspace":"~/workspace","projects":[{"project":"/w/alpha","name":"alpha","startAs":"alpha","beads":[{"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"task","parent":"al-9","labels":["ui"],"ready":true},{"id":"al-2","title":"Pick a font","status":"blocked","priority":0,"type":"bug","labels":[],"ready":false}],"readyError":"bd could not tell which beads are ready: bd did not answer in time"},{"project":"/w/beta","name":"beta","beads":[],"error":"bd could not list the beads: Error: database is locked"}]}"""
        |> Result.mapError Decode.errorToString


roundTrip : ( String, Main.Msg ) -> Test
roundTrip ( name, msg ) =
    test name <|
        \_ ->
            roundTripped msg
                |> Expect.equal (Ok msg)


roundTripped : Main.Msg -> Result Decode.Error Main.Msg
roundTripped msg =
    Decode.decodeValue Main.msgDecoder (Main.encodeMsg msg)


{-| A board with a report that has a time, text and bead, one that has files
alone, and one of which only the id and bead are left.
-}
reportingBoard : Board.Board
reportingBoard =
    Decode.decodeString Board.decoder
        """{"seq":1,"sessions":[],"reports":[{"id":"r3","at":1798296187123,"text":"We need a log","bead":"dk-7"},{"id":"r2","at":1798291620000,"files":["shot.png","trace.log"]},{"id":"r1","bead":"dk-1"}]}"""
        |> Result.withDefault Fixtures.board


reportBeadsRead : Result String Backlog.Backlog
reportBeadsRead =
    Decode.decodeString Backlog.decoder
        """{"projects":[],"reportBeads":[{"id":"dk-7","title":"Keep a log","status":"in_progress"},{"id":"bs-1","error":"docket does not know its project"}]}"""
        |> Result.mapError Decode.errorToString
