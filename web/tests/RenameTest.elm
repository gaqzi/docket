module RenameTest exposing (suite)

{-| Renaming a session from its stack and from its line on the Work tab: the
button, the box in the name's place, what is sent, where the new name shows, and
what a new board, a refusal, a reload and a restored page leave of it.

Session s1 "Fix fonts" runs in project "shop", with docket on. It has a stack
when the board holds its open thread, and a line on the Work tab.

-}

import Api
import BacklogTab
import Board
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)


suite : Test
suite =
    describe "renaming a session"
        [ button
        , box
        , sending
        , limit
        , shownName
        , everywhere
        , newBoards
        , refusal
        , undoing
        , keeping
        ]


button : Test
button =
    describe "the Rename button"
        [ test "is on the stack of a running session that takes messages, named for it" <|
            \_ ->
                loaded threads
                    |> stack
                    |> Query.find [ dataPart "rename-button" ]
                    |> Query.has [ aria "Rename Fix fonts", Selector.exactText "Rename" ]
        , describe "is not on the stack"
            (List.map
                (\( name, running ) ->
                    test name <|
                        \_ ->
                            loaded (boardOf 1 running [ thread "s1" "Fix fonts" ] [])
                                |> counted [ dataPart "rename-button" ] 0
                )
                [ ( "of a session that takes no message", [ { fonts | takesMessages = False } ] )
                , ( "of a session that does not run", [] )
                ]
            )
        , test "is not on the Work line of a session whose remove is pending" <|
            \_ ->
                loadedOn (onWork False) (boardOf 1 [ fonts ] [ thread "s1" "Fix fonts" ] [])
                    |> apply [ Main.RemovePressed "s1", Main.RemoveConfirmed "s1" ]
                    |> counted [ dataPart "rename-button" ] 0
        , test "is only on the Work line of a running session that takes messages" <|
            \_ ->
                loadedOn (onWork False)
                    (boardOf 1
                        [ fonts, { fonts | session = "s2", name = "Deaf", takesMessages = False } ]
                        []
                        [ unitOf "s3" "Gone", unitOf "" "" ]
                    )
                    |> Expect.all
                        [ counted [ dataPart "rename-button" ] 1
                        , view >> Query.find [ dataPart "rename-button" ] >> Query.has [ aria "Rename Fix fonts" ]
                        ]
        , test "is the last thing on the Work line before Message" <|
            \_ ->
                loadedOn (onWork False) (boardOf 1 [ { fonts | docket = "off" } ] [ thread "s1" "Fix fonts" ] [])
                    |> view
                    |> Query.find [ Selector.class "session-line" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.index -2 >> Query.has [ dataPart "rename-button" ]
                        , Query.index -1 >> Query.has [ dataPart "message-button" ]
                        ]
        , describe "a press sends RenamePressed"
            [ test "with the session and no project from a stack" <|
                \_ ->
                    loaded threads
                        |> stack
                        |> Query.find [ dataPart "rename-button" ]
                        |> Event.simulate Event.click
                        |> Event.expect (Main.RenamePressed "s1" "")
            , test "with the session and the project of the line from a Work line" <|
                \_ ->
                    onLine
                        |> view
                        |> Query.find [ dataPart "rename-button" ]
                        |> Event.simulate Event.click
                        |> Event.expect (Main.RenamePressed "s1" "shop")
            ]
        ]


box : Test
box =
    describe "the box"
        [ test "stands in the place of the stack's name, holding it" <|
            \_ ->
                apply [ pressStack ] (loaded threads)
                    |> Expect.all
                        [ boxHolds "Fix fonts"
                        , view >> Query.find [ dataPart "rename-box" ] >> Query.find [ Selector.tag "input" ] >> Query.has [ aria "New name for Fix fonts" ]
                        , stack >> Query.has [ dataPart "rename-box" ]
                        , stack >> Query.findAll [ dataPart "session" ] >> Query.count (Expect.equal 0)
                        ]
        , test "stands in the place of the Work line's name, holding it" <|
            \_ ->
                apply [ pressLine ] onLine
                    |> Expect.all
                        [ boxHolds "Fix fonts"
                        , line >> Query.has [ dataPart "rename-box" ]
                        , line >> Query.findAll [ dataPart "label" ] >> Query.count (Expect.equal 0)
                        ]
        , test "opens under the pressed line of a session with lines in two projects" <|
            \_ ->
                loadedOn (onWork False) (boardOf 1 [ fonts ] [] [ unitOf "s1" "Fix fonts", { unit | project = "till", unit = "dk-2" } ])
                    |> apply [ Main.RenamePressed "s1" "till" ]
                    |> Expect.all
                        [ counted [ dataPart "rename-box" ] 1
                        , view >> Query.findAll [ dataPiece "work-project" ] >> Query.index 1 >> Query.has [ dataPart "rename-box" ]
                        ]
        , describe "a control of it produces its message"
            (List.map
                (\( name, control, ( event, msg ) ) ->
                    test name <|
                        \_ ->
                            apply [ pressStack ] (loaded threads)
                                |> view
                                |> Query.find [ dataPart "rename-box" ]
                                |> Query.find control
                                |> Event.simulate event
                                |> Event.expect msg
                )
                [ ( "typing", [ Selector.tag "input" ], ( Event.input "Beads", Main.RenameTyped "Beads" ) )
                , ( "Enter", [ Selector.tag "input" ], ( Fixtures.keyDown "Enter" False, Main.RenameSubmitted ) )
                , ( "Escape", [ Selector.tag "input" ], ( Fixtures.keyDown "Escape" False, Main.RenameCancelled ) )
                , ( "Save", [ dataPart "save" ], ( Event.click, Main.RenameSubmitted ) )
                , ( "Cancel", [ dataPart "cancel" ], ( Event.click, Main.RenameCancelled ) )
                ]
            )
        , test "Enter on a phone submits though the keyboard turned Shift on by itself" <|
            \_ ->
                apply [ pressStack ] (loadedOn (onThreads True) threads)
                    |> view
                    |> Query.find [ dataPart "rename-box" ]
                    |> Query.find [ Selector.tag "input" ]
                    |> Event.simulate (Fixtures.keyDown "Enter" True)
                    |> Event.expect Main.RenameSubmitted
        , test "Cancel closes it, sends nothing, keeps the name and drops the text" <|
            \_ ->
                apply [ pressStack, typed "Beads order" ] (loaded threads)
                    |> Expect.all
                        [ \m -> Main.requestsFor m Main.RenameCancelled |> Expect.equal []
                        , apply [ Main.RenameCancelled ]
                            >> Expect.all [ boxes 0, stackName "Fix fonts", counted [ dataPart "unsent" ] 0 ]
                        , apply [ Main.RenameCancelled, pressStack ] >> boxHolds "Fix fonts"
                        ]
        , test "opening a second box closes the first and drops its text" <|
            \_ ->
                apply [ Main.RenamePressed "s1" "shop", typed "draft", Main.RenamePressed "s2" "shop" ]
                    (loadedOn (onWork False) (boardOf 1 [ fonts, amy ] [] []))
                    |> Expect.all
                        [ boxes 1
                        , boxHolds "Amy"
                        , apply [ Main.RenamePressed "s1" "shop" ] >> Expect.all [ boxes 1, boxHolds "Fix fonts" ]
                        ]
        ]


sending : Test
sending =
    describe "submitting the box"
        [ describe "sends the name without the white space around it, and closes the box"
            (List.map
                (\( name, text, sent ) ->
                    test name <|
                        \_ ->
                            apply [ pressStack, typed text ] (loaded threads)
                                |> Expect.all
                                    [ \m -> Main.requestsFor m submit |> Fixtures.sameRequests [ renameRequest 1 "s1" sent ]
                                    , apply [ submit ] >> boxes 0
                                    ]
                )
                [ ( "a new name", "Beads order", "Beads order" )
                , ( "a name with white space around it", " \t Beads order  ", "Beads order" )
                , ( "quotes, a slash, a leading hyphen, emoji and a shell expansion as typed", "-n \"a/b\" 'c' 🎉 $(x)", "-n \"a/b\" 'c' 🎉 $(x)" )
                ]
            )
        , describe "sends nothing and closes the box"
            (List.map
                (\( name, text ) ->
                    test name <|
                        \_ ->
                            apply [ pressStack, typed text ] (loaded threads)
                                |> Expect.all
                                    [ boxes 1
                                    , \m -> Main.requestsFor m submit |> Expect.equal []
                                    , apply [ submit ] >> Expect.all [ boxes 0, stackName "Fix fonts", counted [ dataPart "unsent" ] 0 ]
                                    ]
                )
                [ ( "on an empty name", "" )
                , ( "on white space only", " \t " )
                , ( "on the name the session has", "Fix fonts" )
                , ( "on the name the session has with white space around it", "  Fix fonts " )
                ]
            )
        ]


limit : Test
limit =
    describe "the limit of 100 code points"
        [ describe "a name of 100 is sent, with nothing said under the box"
            (List.map
                (\( name, text, sent ) ->
                    test name <|
                        \_ ->
                            apply [ pressStack, typed text ] (loaded threads)
                                |> Expect.all
                                    [ tooLong 0
                                    , \m -> Main.requestsFor m submit |> Fixtures.sameRequests [ renameRequest 1 "s1" sent ]
                                    ]
                )
                [ ( "emoji, each two UTF-16 units", String.repeat 100 "🎉", String.repeat 100 "🎉" )
                , ( "letters with white space around them", "  " ++ String.repeat 100 "a" ++ "  ", String.repeat 100 "a" )
                ]
            )
        , describe "a name of 101 is said to be too long and is not sent"
            (List.map
                (\( name, text ) ->
                    test name <|
                        \_ ->
                            apply [ pressStack, typed text ] (loaded threads)
                                |> Expect.all
                                    [ tooLong 1
                                    , \m -> Main.requestsFor m submit |> Expect.equal []
                                    , apply [ submit ] >> Expect.all [ boxHolds text, tooLong 1 ]
                                    ]
                )
                [ ( "letters", String.repeat 101 "a" )
                , ( "emoji", String.repeat 101 "🎉" )
                ]
            )
        , test "a longer name given in the terminal is shown whole, held whole and not sent back" <|
            \_ ->
                let
                    long : String
                    long =
                        String.repeat 150 "n"
                in
                loaded (boardOf 1 [ { fonts | name = long } ] [ thread "s1" long ] [])
                    |> Expect.all
                        [ stackName long
                        , apply [ pressStack ] >> boxHolds long
                        , apply [ pressStack ] >> (\m -> Main.requestsFor m submit |> Expect.equal [])
                        ]
        ]


shownName : Test
shownName =
    describe "the new name"
        [ test "shows at once on the stack and the Work line, as not sent yet" <|
            \_ ->
                renamed
                    |> Expect.all
                        [ stackName "Beads order"
                        , stack >> Query.find [ dataPart "unsent" ] >> Query.has [ Selector.exactText "Not sent yet" ]
                        , stack >> Query.find [ dataPart "rename-button" ] >> Query.has [ aria "Rename Beads order" ]
                        , apply [ Main.TabOpened "work" ]
                            >> Expect.all
                                [ lineName "Beads order"
                                , line >> Query.find [ dataPart "unsent" ] >> Query.has [ Selector.exactText "Not sent yet" ]
                                ]
                        ]
        , test "stays, without the mark, once docket has taken it and before a board shows it" <|
            \_ ->
                apply [ landed 1 2, board threads ] renamed
                    |> Expect.all [ stackName "Beads order", counted [ dataPart "unsent" ] 0 ]
        , test "gives way to what a later board calls the session" <|
            \_ ->
                renamed
                    |> Expect.all
                        [ stackName "Beads order"
                        , apply [ landed 1 2, board (named 3 "Scheduler") ] >> stackName "Scheduler"
                        ]
        , test "a lost reply is sent again under the same change id, and the name stays not sent" <|
            \_ ->
                apply [ Main.ChangeReplied (changeId 1) Sync.Failed ] renamed
                    |> Expect.all
                        [ stackName "Beads order"
                        , stack >> Query.has [ dataPart "unsent" ]
                        , \m -> Main.requestsFor m Main.RetryTicked |> Fixtures.sameRequests [ renameRequest 1 "s1" "Beads order" ]
                        , apply [ Main.RetryTicked, landed 1 2 ] >> counted [ dataPart "unsent" ] 0
                        ]
        , test "stays on the line of a session that no longer runs, over the name its unit gives" <|
            \_ ->
                apply [ pressLine, typed "Beads order", submit, board (boardOf 2 [] [] [ unitOf "s1" "Fix fonts" ]) ] onLine
                    |> lineName "Beads order"
        , test "of two quick renames the last shows throughout and is sent after the first" <|
            \_ ->
                let
                    twice : Main.Model
                    twice =
                        apply [ pressStack, typed "Scheduler", submit ] renamed
                in
                twice
                    |> Expect.all
                        [ stackName "Scheduler"
                        , \m -> Main.requestsFor m (landed 1 2) |> Fixtures.sameRequests [ renameRequest 2 "s1" "Scheduler", Api.boardRequest "page-1" 1 Nothing ]
                        , apply [ landed 1 2, board (named 2 "Beads order") ]
                            >> Expect.all [ stackName "Scheduler", stack >> Query.has [ dataPart "unsent" ] ]
                        ]
        ]


everywhere : Test
everywhere =
    describe "wherever else docket names the session, the new name shows"
        [ test "after replaced by, on the stack of the session it took over from" <|
            \_ ->
                let
                    old : Board.Session
                    old =
                        thread "s0" "Old one"
                in
                loaded (boardOf 1 [ fonts ] [ { old | replacedBy = Just "s1" }, thread "s1" "Fix fonts" ] [])
                    |> apply [ pressStack, typed "Beads order", submit ]
                    |> view
                    |> Query.find [ Selector.id "stack-s0" ]
                    |> Query.find [ dataPart "session-mark" ]
                    |> Query.has [ Selector.exactText "Beads order" ]
        , test "on the backlog's link to a bead's session" <|
            \_ ->
                let
                    bead : { id : String, title : String, status : String, priority : Int, kind : String, parent : Maybe String, labels : List String, ready : Bool }
                    bead =
                        { id = "dk-1", title = "A title", status = "in_progress", priority = 1, kind = "task", parent = Nothing, labels = [], ready = False }
                in
                loaded (boardOf 1 [ fonts ] [ thread "s1" "Fix fonts" ] [ unit ])
                    |> apply
                        [ pressStack
                        , typed "Beads order"
                        , submit
                        , Main.TabOpened "backlog"
                        , Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Ok { seq = 0, workspace = "", projects = [ { project = "/w/shop", name = "shop", startAs = Nothing, beads = [ bead ], error = Nothing, readyError = Nothing } ], reportBeads = [] }))
                        ]
                    |> view
                    |> Query.find [ Selector.tag "button", dataPart "session" ]
                    |> Query.has [ Selector.exactText "Beads order" ]
        , test "in the question Remove asks on the stack" <|
            \_ ->
                apply [ Main.RemovePressed "s1" ] renamed
                    |> stack
                    |> Query.find [ dataPart "remove-question" ]
                    |> Query.has [ Selector.exactText "Remove Beads order from the docket?" ]
        , test "in the line that says the session was removed" <|
            \_ ->
                apply [ Main.RemovePressed "s1", Main.RemoveConfirmed "s1" ] renamed
                    |> view
                    |> Query.find [ dataPart "removed" ]
                    |> Query.has [ Selector.exactText "Removed Beads order" ]
        ]


newBoards : Test
newBoards =
    describe "a later board with the box open"
        [ test "leaves the text while the session is renamed elsewhere and other stacks come" <|
            \_ ->
                apply
                    [ pressStack
                    , typed "draft"
                    , board (boardOf 2 [ { fonts | name = "Scheduler" }, amy ] [ thread "s2" "Amy", thread "s1" "Scheduler" ] [])
                    ]
                    (loaded threads)
                    |> Expect.all [ boxes 1, boxHolds "draft" ]
        , test "leaves the box's stack where it is in the page when the two stacks before it go, so that the box keeps the cursor" <|
            \_ ->
                let
                    three : Board.Board
                    three =
                        boardOf 1 [ fonts ] [ thread "s2" "Amy", thread "s3" "Max", thread "s1" "Fix fonts" ] []
                in
                apply [ pressStack, typed "draft", board (boardOf 2 [ fonts ] [ thread "s1" "Fix fonts" ] []) ] (loaded three)
                    |> view
                    |> Query.find [ Selector.class "board-stacks" ]
                    |> Fixtures.childrenAre [ Fixtures.Empty, Fixtures.Empty, Fixtures.Holds (dataPart "rename-box") ]
        , test "closes the box for good when the stack it is on goes" <|
            \_ ->
                apply [ pressStack, typed "draft", board (boardOf 2 [ fonts ] [] []) ] (loaded threads)
                    |> Expect.all
                        [ \_ -> apply [ pressStack ] (loaded threads) |> boxes 1
                        , boxes 0
                        , apply [ board (named 3 "Fix fonts") ] >> boxes 0
                        ]
        , test "closes the box for good when the Work line it is on goes" <|
            \_ ->
                apply [ pressLine, typed "draft", board (boardOf 2 [] [] []) ] onLine
                    |> Expect.all
                        [ \_ -> apply [ pressLine ] onLine |> boxes 1
                        , boxes 0
                        , counted [ dataPiece "work-session" ] 0
                        , apply [ board (boardOf 3 [ fonts ] [] []) ] >> boxes 0
                        ]
        , test "puts a new line last in the page and places it by CSS order, so that the box keeps the cursor" <|
            \_ ->
                loadedOn (onWork False) (boardOf 1 [ { fonts | name = "Zed" } ] [] [])
                    |> apply [ pressLine, board (boardOf 2 [ { fonts | name = "Zed" }, amy, { fonts | session = "s3", name = "Max" } ] [] []) ]
                    |> Expect.all
                        [ view >> Query.find [ dataPiece "work-project" ] >> Query.findAll [ Selector.style "order" "0", Selector.containing [ dataPart "label", Selector.exactText "Amy" ] ] >> Query.count (Expect.equal 1)
                        , counted [ Selector.style "order" "1", Selector.containing [ dataPart "label", Selector.exactText "Max" ] ] 1
                        , counted [ Selector.style "order" "2", Selector.containing [ dataPart "rename-box" ] ] 1
                        , view >> Query.findAll [ dataPiece "work-session" ] >> Query.index 0 >> Query.has [ dataPart "rename-box" ]
                        ]
        ]


refusal : Test
refusal =
    describe "a rename docket refuses"
        [ test "shows on the stack the old name, why, and what was typed, with no mark of not sent" <|
            \_ ->
                apply [ board (boardOf 1 [] [ thread "s1" "Fix fonts" ] []), refused 1 "session s1 has ended" ] renamed
                    |> Expect.all
                        [ stackName "Fix fonts"
                        , stack >> refusedFor "session s1 has ended"
                        , stack >> Query.has [ Selector.text "Beads order" ]
                        , counted [ dataPart "unsent" ] 0
                        ]
        , test "shows the same on the Work line" <|
            \_ ->
                apply [ pressLine, typed "Beads order", submit, refused 1 "unknown session s1" ] onLine
                    |> Expect.all
                        [ lineName "Fix fonts"
                        , line >> refusedFor "unknown session s1"
                        , line >> Query.has [ Selector.text "Beads order" ]
                        ]
        , test "shows until the next rename, over later boards and a cancelled box" <|
            \_ ->
                apply [ refused 1 "no", board (named 2 "Fix fonts"), pressStack, Main.RenameCancelled ] renamed
                    |> Expect.all
                        [ stack >> refusedFor "no"
                        , apply [ pressStack, typed "Scheduler", submit ]
                            >> Expect.all [ counted [ dataPart "rename-refused" ] 0, stackName "Scheduler" ]
                        ]
        , test "is not shown while a newer rename of the session waits, nor after docket takes that one" <|
            \_ ->
                apply [ pressStack, typed "Bad", submit, pressStack, typed "Good", submit, refused 1 "no" ] (loaded threads)
                    |> Expect.all
                        [ Expect.all [ stackName "Good", counted [ dataPart "rename-refused" ] 0 ]
                        , apply [ landed 2 2 ] >> Expect.all [ stackName "Good", counted [ dataPart "rename-refused" ] 0 ]
                        ]
        , test "shows while a rename of another session waits" <|
            \_ ->
                apply [ pressStack, typed "Beads order", submit, Main.RenamePressed "s2" "", typed "Scheduler", submit, refused 1 "no" ]
                    (loaded (boardOf 1 [ fonts, amy ] [ thread "s1" "Fix fonts", thread "s2" "Amy" ] []))
                    |> stack
                    |> refusedFor "no"
        , describe "keeps the Work line of a session with no stack or line left"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply ([ pressLine, typed "Beads order", submit ] ++ msgs) onLine
                                |> Expect.all
                                    [ counted [ dataPiece "work-session" ] 1
                                    , view >> Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "name" ] >> Query.has [ Selector.exactText "shop" ]
                                    , lineName "Fix fonts"
                                    , line >> refusedFor "unknown session s1"
                                    , counted [ dataPart "rename-button" ] 0
                                    ]
                )
                [ ( "when it goes before the refusal", [ board (boardOf 2 [] [] []), refused 1 "unknown session s1" ] )
                , ( "when it goes after the refusal", [ refused 1 "unknown session s1", board (boardOf 2 [] [] []) ] )
                , ( "when it stops running and is held with no cards", [ refused 1 "unknown session s1", board (boardOf 2 [] [ cardless ] []) ] )
                ]
            )
        , test "under the session's former id shows on the line of the one that runs now" <|
            \_ ->
                apply
                    [ pressLine
                    , typed "Beads order"
                    , submit
                    , refused 1 "no"
                    , board (boardOf 2 [ { fonts | session = "s9", formerly = [ "s1" ] } ] [] [])
                    ]
                    onLine
                    |> line
                    |> refusedFor "no"
        ]


undoing : Test
undoing =
    describe "the page's undo"
        [ test "takes nothing back with only a rename waiting, then or once docket has taken it" <|
            \_ ->
                renamed
                    |> Expect.all
                        [ \m -> Main.requestsFor m Main.UndoKeyed |> Expect.equal []
                        , apply [ Main.UndoKeyed ]
                            >> Expect.all
                                [ stackName "Beads order"
                                , \m -> Main.requestsFor m (landed 1 2) |> Fixtures.sameRequests [ Api.boardRequest "page-1" 1 Nothing ]
                                ]
                        ]
        , test "passes over a rename docket has taken and takes back the card the board offers" <|
            \_ ->
                let
                    offered : Board.Board
                    offered =
                        { threads | undo = Just "card-of-s1" }
                in
                apply [ pressStack, typed "Beads order", submit, landed 1 2 ] (loaded offered)
                    |> Expect.all
                        [ \m -> Main.requestsFor m Main.UndoKeyed |> Fixtures.sameRequests [ Api.undoRequest "page-1" (changeId 2) "card-of-s1" ]
                        , apply [ Main.UndoKeyed ] >> stackName "Beads order"
                        ]
        ]


keeping : Test
keeping =
    describe "what a page keeps"
        [ test "over a reload, a rename not yet sent shows its name as not sent yet" <|
            \_ ->
                reloaded [ pressStack, typed "Beads order", submit ]
                    |> apply [ board threads ]
                    |> Expect.all
                        [ stackName "Beads order"
                        , stack >> Query.find [ dataPart "unsent" ] >> Query.has [ Selector.exactText "Not sent yet" ]
                        , apply [ landed 1 2 ] >> counted [ dataPart "unsent" ] 0
                        ]
        , test "over a reload, a rename still to be sent that docket then refuses shows the refusal" <|
            \_ ->
                reloaded [ pressStack, typed "Beads order", submit ]
                    |> apply [ board threads, refused 1 "no" ]
                    |> Expect.all [ stackName "Fix fonts", stack >> refusedFor "no" ]
        , test "over a reload, a refusal is gone" <|
            \_ ->
                reloaded [ pressStack, typed "Beads order", submit, refused 1 "no" ]
                    |> apply [ board threads ]
                    |> Expect.all [ stackName "Fix fonts", counted [ dataPart "rename-refused" ] 0 ]
        , describe "in its saved model, as a report carries it"
            (List.map
                (\( name, saved, want ) ->
                    test name <|
                        \_ ->
                            saved
                                |> Main.encodeModel
                                |> Decode.decodeValue Main.modelDecoder
                                |> Result.map want
                                |> Result.withDefault (Expect.fail "the saved model does not decode")
                )
                [ ( "an open box and its text", apply [ pressStack, typed "draft" ] (loaded threads), boxHolds "draft" )
                , ( "a rename not yet sent", renamed, stackName "Beads order" )
                , ( "a refused rename", apply [ refused 1 "no" ] renamed, stack >> refusedFor "no" )
                ]
            )
        , test "a saved model with no box and no rename holds nothing of renaming, as one saved before, and decodes" <|
            \_ ->
                loaded threads
                    |> Main.encodeModel
                    |> Expect.all
                        [ Decode.decodeValue (Decode.keyValuePairs Decode.value)
                            >> Result.map (List.map Tuple.first >> List.filter (String.toLower >> String.contains "rename"))
                            >> Expect.equal (Ok [])
                        , Decode.decodeValue Main.modelDecoder
                            >> Result.map (stackName "Fix fonts")
                            >> Result.withDefault (Expect.fail "the saved model does not decode")
                        ]
        ]



-- THE BOARD


fonts : Board.Running
fonts =
    let
        base : Board.Running
        base =
            Fixtures.running "s1"
    in
    { base | name = "Fix fonts", project = "shop", takesMessages = True }


amy : Board.Running
amy =
    { fonts | session = "s2", name = "Amy" }


{-| A session with one open thread, whose card has an id of its own.
-}
thread : String -> String -> Board.Session
thread id name =
    let
        card : Board.Card
        card =
            Fixtures.card

        base : Board.Session
        base =
            Fixtures.session [ { card | id = "card-of-" ++ id } ]
    in
    { base | session = id, project = "/w/shop", name = Just name }


{-| s1 as a board holds it with no card left.
-}
cardless : Board.Session
cardless =
    let
        base : Board.Session
        base =
            thread "s1" "Fix fonts"
    in
    { base | cards = [] }


unit : Board.Unit
unit =
    Fixtures.unitIn "shop" "s1" "dk-1"


unitOf : String -> String -> Board.Unit
unitOf session name =
    { unit | unit = "dk-" ++ session, session = session, sessionName = name }


boardOf : Int -> List Board.Running -> List Board.Session -> List Board.Unit -> Board.Board
boardOf seq running sessions units =
    { notifications = Nothing, schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = running, prefixes = [], units = units, sessions = sessions, reports = [] }


{-| s1 with its thread, called this.
-}
named : Int -> String -> Board.Board
named seq name =
    boardOf seq [ { fonts | name = name } ] [ thread "s1" name ] []


threads : Board.Board
threads =
    named 1 "Fix fonts"



-- THE PAGE


onPage : String -> Bool -> Main.Model
onPage screen touch =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = screen, unsent = Nothing, touch = touch, connection = Fixtures.connection }
        |> Tuple.first


onThreads : Bool -> Main.Model
onThreads =
    onPage "board"


onWork : Bool -> Main.Model
onWork =
    onPage "work"


loadedOn : Main.Model -> Board.Board -> Main.Model
loadedOn model shown =
    apply [ board shown ] model


{-| The Threads tab of a computer showing this board.
-}
loaded : Board.Board -> Main.Model
loaded =
    loadedOn (onThreads False)


{-| The Work tab with s1's line and no thread.
-}
onLine : Main.Model
onLine =
    loadedOn (onWork False) (boardOf 1 [ fonts ] [] [])


{-| The Threads tab after s1 was renamed to "Beads order" on its stack.
-}
renamed : Main.Model
renamed =
    apply [ pressStack, typed "Beads order", submit ] (loaded threads)


board : Board.Board -> Main.Msg
board shown =
    Main.BoardLoaded Nothing (Ok shown)


pressStack : Main.Msg
pressStack =
    Main.RenamePressed "s1" ""


pressLine : Main.Msg
pressLine =
    Main.RenamePressed "s1" "shop"


typed : String -> Main.Msg
typed =
    Main.RenameTyped


submit : Main.Msg
submit =
    Main.RenameSubmitted


landed : Int -> Int -> Main.Msg
landed n seq =
    Main.ChangeReplied (changeId n) (Sync.Landed seq)


refused : Int -> String -> Main.Msg
refused n why =
    Main.ChangeReplied (changeId n) (Sync.Refused why)


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


{-| A Threads page loaded anew, finding what these messages left in storage.
-}
reloaded : List Main.Msg -> Main.Model
reloaded msgs =
    let
        held : List Encode.Value
        held =
            List.foldl
                (\msg ( model, stored ) -> ( apply [ msg ] model, List.foldl Fixtures.storageWrite stored (Main.unsentWritesFor model msg) ))
                ( loaded threads, [] )
                msgs
                |> Tuple.second
    in
    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = Just (Encode.encode 0 (Encode.list identity held)), touch = False, connection = Fixtures.connection }
        |> Tuple.first



-- REQUESTS


changeId : Int -> String
changeId n =
    "page-1:" ++ String.fromInt n


renameRequest : Int -> String -> String -> Api.Request
renameRequest n session name =
    { method = "POST"
    , url = "/api/sessions/" ++ session ++ "/name"
    , headers = [ ( "Docket-Page", "page-1" ), ( "Docket-Change", changeId n ) ]
    , body = Just (Encode.object [ ( "name", Encode.string name ) ])
    , timeout = Just 10000
    }



-- THE VIEW


view : Main.Model -> Query.Single Main.Msg
view model =
    Main.view model |> Query.fromHtml


stack : Main.Model -> Query.Single Main.Msg
stack =
    view >> Query.find [ Selector.id "stack-s1" ]


{-| The first Work line.
-}
line : Main.Model -> Query.Single Main.Msg
line =
    view >> Query.findAll [ dataPiece "work-session" ] >> Query.index 0


stackName : String -> Main.Model -> Expectation
stackName name =
    stack >> Query.find [ dataPart "session" ] >> Query.has [ Selector.exactText name ]


lineName : String -> Main.Model -> Expectation
lineName name =
    line >> Query.find [ dataPart "label" ] >> Query.has [ Selector.exactText name ]


counted : List Selector -> Int -> Main.Model -> Expectation
counted selectors want =
    view >> Query.findAll selectors >> Query.count (Expect.equal want)


boxes : Int -> Main.Model -> Expectation
boxes =
    counted [ dataPart "rename-box" ]


boxHolds : String -> Main.Model -> Expectation
boxHolds text =
    view
        >> Query.find [ dataPart "rename-box" ]
        >> Query.find [ Selector.tag "input" ]
        >> Query.has [ Selector.attribute (Html.Attributes.value text) ]


{-| How many times the open box says that the name is too long.
-}
tooLong : Int -> Main.Model -> Expectation
tooLong times =
    view
        >> Query.find [ dataPart "rename-box" ]
        >> Query.findAll [ Selector.exactText "at most 100 characters" ]
        >> Query.count (Expect.equal times)


refusedFor : String -> Query.Single Main.Msg -> Expectation
refusedFor why =
    Query.find [ dataPart "rename-refused" ] >> Query.has [ Selector.text ("Not renamed: " ++ why) ]


aria : String -> Selector
aria name =
    Selector.attribute (Html.Attributes.attribute "aria-label" name)


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)


dataPiece : String -> Selector
dataPiece name =
    Selector.attribute (Html.Attributes.attribute "data-piece" name)
