module Sessions.RenameTest exposing (suite)

{-| Renaming a session from its stack and from its line on the Work section: the
button, the box in the name's place, what is sent, where the new name shows, and
what a new snapshot, a refusal, a reload and a restored page leave of it.

Session s1 "Fix fonts" runs in project "shop", with docket on. It has a stack
when the snapshot holds its open thread, and a line on the Work section.

-}

import Backlog.BacklogSection as BacklogSection
import Connection.Requests as Requests
import Expect exposing (Expectation)
import Fixtures exposing (emptyBacklog, emptyBoard, emptyItem, emptyProject)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import Sessions.Removing as Removing
import Sessions.Rename as Rename
import State.Snapshot as Snapshot
import State.Snapshot.Backlog as Backlog
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.Threads as Threads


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
                    |> apply [ Page.RemovingMsg (Removing.RemovePressed "s1"), Page.RemovingMsg (Removing.RemoveConfirmed "s1") ]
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
                        , viewing >> Query.find [ dataPart "rename-button" ] >> Query.has [ aria "Rename Fix fonts" ]
                        ]
        , test "is the last thing on the Work line before Message" <|
            \_ ->
                loadedOn (onWork False) (boardOf 1 [ { fonts | docket = "off" } ] [ thread "s1" "Fix fonts" ] [])
                    |> viewing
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
                        |> Event.expect (Page.RenameMsg (Rename.RenamePressed "s1" ""))
            , test "with the session and the project of the line from a Work line" <|
                \_ ->
                    onLine
                        |> viewing
                        |> Query.find [ dataPart "rename-button" ]
                        |> Event.simulate Event.click
                        |> Event.expect (Page.RenameMsg (Rename.RenamePressed "s1" "shop"))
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
                        , viewing >> Query.find [ dataPart "rename-box" ] >> Query.find [ Selector.tag "input" ] >> Query.has [ aria "New name for Fix fonts" ]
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
                    |> apply [ Page.RenameMsg (Rename.RenamePressed "s1" "till") ]
                    |> Expect.all
                        [ counted [ dataPart "rename-box" ] 1
                        , viewing >> Query.findAll [ dataPiece "work-project" ] >> Query.index 1 >> Query.has [ dataPart "rename-box" ]
                        ]
        , describe "a control of it produces its message"
            (List.map
                (\( name, control, ( event, msg ) ) ->
                    test name <|
                        \_ ->
                            apply [ pressStack ] (loaded threads)
                                |> viewing
                                |> Query.find [ dataPart "rename-box" ]
                                |> Query.find control
                                |> Event.simulate event
                                |> Event.expect msg
                )
                [ ( "typing", [ Selector.tag "input" ], ( Event.input "Beads", Page.RenameMsg (Rename.RenameTyped "Beads") ) )
                , ( "Enter", [ Selector.tag "input" ], ( TestPage.keyDown "Enter" False, Page.RenameMsg Rename.RenameSubmitted ) )
                , ( "Escape", [ Selector.tag "input" ], ( TestPage.keyDown "Escape" False, Page.RenameMsg Rename.RenameCancelled ) )
                , ( "Save", [ dataPart "save" ], ( Event.click, Page.RenameMsg Rename.RenameSubmitted ) )
                , ( "Cancel", [ dataPart "cancel" ], ( Event.click, Page.RenameMsg Rename.RenameCancelled ) )
                ]
            )
        , test "Enter on a phone submits though the keyboard turned Shift on by itself" <|
            \_ ->
                apply [ pressStack ] (loadedOn (onThreads True) threads)
                    |> viewing
                    |> Query.find [ dataPart "rename-box" ]
                    |> Query.find [ Selector.tag "input" ]
                    |> Event.simulate (TestPage.keyDown "Enter" True)
                    |> Event.expect (Page.RenameMsg Rename.RenameSubmitted)
        , test "Cancel closes it, sends nothing, keeps the name and drops the text" <|
            \_ ->
                apply [ pressStack, typed "Beads order" ] (loaded threads)
                    |> Expect.all
                        [ \m -> Main.requestsFor m (Page.RenameMsg Rename.RenameCancelled) |> Expect.equal []
                        , apply [ Page.RenameMsg Rename.RenameCancelled ]
                            >> Expect.all [ boxes 0, stackName "Fix fonts", counted [ dataPart "unsent" ] 0 ]
                        , apply [ Page.RenameMsg Rename.RenameCancelled, pressStack ] >> boxHolds "Fix fonts"
                        ]
        , test "opening a second box closes the first and drops its text" <|
            \_ ->
                apply [ Page.RenameMsg (Rename.RenamePressed "s1" "shop"), typed "draft", Page.RenameMsg (Rename.RenamePressed "s2" "shop") ]
                    (loadedOn (onWork False) (boardOf 1 [ fonts, amy ] [] []))
                    |> Expect.all
                        [ boxes 1
                        , boxHolds "Amy"
                        , apply [ Page.RenameMsg (Rename.RenamePressed "s1" "shop") ] >> Expect.all [ boxes 1, boxHolds "Fix fonts" ]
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
                                    [ \m -> Main.requestsFor m submit |> TestPage.sameRequests [ renameRequest 1 "s1" sent ]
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
                                    , \m -> Main.requestsFor m submit |> TestPage.sameRequests [ renameRequest 1 "s1" sent ]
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
                        , apply [ Page.TabOpened "work" ]
                            >> Expect.all
                                [ lineName "Beads order"
                                , line >> Query.find [ dataPart "unsent" ] >> Query.has [ Selector.exactText "Not sent yet" ]
                                ]
                        ]
        , test "stays, without the mark, once docket has taken it and before a board shows it" <|
            \_ ->
                apply [ landed 1 2, TestPage.boardLoaded threads ] renamed
                    |> Expect.all [ stackName "Beads order", counted [ dataPart "unsent" ] 0 ]
        , test "gives way to what a later board calls the session" <|
            \_ ->
                renamed
                    |> Expect.all
                        [ stackName "Beads order"
                        , apply [ landed 1 2, TestPage.boardLoaded (named 3 "Scheduler") ] >> stackName "Scheduler"
                        ]
        , test "a lost reply is sent again under the same change id, and the name stays not sent" <|
            \_ ->
                apply [ TestPage.replyFailed (changeId 1) ] renamed
                    |> Expect.all
                        [ stackName "Beads order"
                        , stack >> Query.has [ dataPart "unsent" ]
                        , \m -> Main.requestsFor m Page.RetryTicked |> TestPage.sameRequests [ renameRequest 1 "s1" "Beads order" ]
                        , apply [ Page.RetryTicked, landed 1 2 ] >> counted [ dataPart "unsent" ] 0
                        ]
        , test "stays on the line of a session that no longer runs, over the name its unit gives" <|
            \_ ->
                apply [ pressLine, typed "Beads order", submit, TestPage.boardLoaded (boardOf 2 [] [] [ unitOf "s1" "Fix fonts" ]) ] onLine
                    |> lineName "Beads order"
        , test "of two quick renames the last shows throughout and is sent after the first" <|
            \_ ->
                let
                    twice : Page.Model
                    twice =
                        apply [ pressStack, typed "Scheduler", submit ] renamed
                in
                twice
                    |> Expect.all
                        [ stackName "Scheduler"
                        , \m -> Main.requestsFor m (landed 1 2) |> TestPage.sameRequests [ renameRequest 2 "s1" "Scheduler", Requests.boardRequest "page-1" 1 Nothing ]
                        , apply [ landed 1 2, TestPage.boardLoaded (named 2 "Beads order") ]
                            >> Expect.all [ stackName "Scheduler", stack >> Query.has [ dataPart "unsent" ] ]
                        ]
        ]


everywhere : Test
everywhere =
    describe "wherever else docket names the session, the new name shows"
        [ test "after replaced by, on the stack of the session it took over from" <|
            \_ ->
                let
                    old : Snapshot.Session
                    old =
                        thread "s0" "Old one"
                in
                loaded (boardOf 1 [ fonts ] [ { old | replacedBy = Just "s1" }, thread "s1" "Fix fonts" ] [])
                    |> apply [ pressStack, typed "Beads order", submit ]
                    |> viewing
                    |> Query.find [ Selector.id "stack-s0" ]
                    |> Query.find [ dataPart "session-mark" ]
                    |> Query.has [ Selector.exactText "Beads order" ]
        , test "on the backlog's link to a bead's session" <|
            \_ ->
                let
                    bead : Backlog.Item
                    bead =
                        { emptyItem | id = "dk-1", title = "A title", status = "in_progress" }
                in
                loaded (boardOf 1 [ fonts ] [ thread "s1" "Fix fonts" ] [ unit ])
                    |> apply
                        [ pressStack
                        , typed "Beads order"
                        , submit
                        , Page.TabOpened "backlog"
                        , Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Ok { emptyBacklog | projects = [ { emptyProject | project = "/w/shop", name = "shop", beads = [ bead ] } ] }))
                        ]
                    |> viewing
                    |> Query.find [ Selector.tag "button", dataPart "session" ]
                    |> Query.has [ Selector.exactText "Beads order" ]
        , test "in the question Remove asks on the stack" <|
            \_ ->
                apply [ Page.RemovingMsg (Removing.RemovePressed "s1") ] renamed
                    |> stack
                    |> Query.find [ dataPart "remove-question" ]
                    |> Query.has [ Selector.exactText "Remove Beads order from the docket?" ]
        , test "in the line that says the session was removed" <|
            \_ ->
                apply [ Page.RemovingMsg (Removing.RemovePressed "s1"), Page.RemovingMsg (Removing.RemoveConfirmed "s1") ] renamed
                    |> viewing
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
                    , TestPage.boardLoaded (boardOf 2 [ { fonts | name = "Scheduler" }, amy ] [ thread "s2" "Amy", thread "s1" "Scheduler" ] [])
                    ]
                    (loaded threads)
                    |> Expect.all [ boxes 1, boxHolds "draft" ]
        , test "leaves the box's stack where it is in the page when the two stacks before it go, so that the box keeps the cursor" <|
            \_ ->
                let
                    three : Snapshot.Snapshot
                    three =
                        boardOf 1 [ fonts ] [ thread "s2" "Amy", thread "s3" "Max", thread "s1" "Fix fonts" ] []
                in
                apply [ pressStack, typed "draft", TestPage.boardLoaded (boardOf 2 [ fonts ] [ thread "s1" "Fix fonts" ] []) ] (loaded three)
                    |> viewing
                    |> Query.find [ Selector.class "board-stacks" ]
                    |> TestQuery.childrenAre [ TestQuery.Empty, TestQuery.Empty, TestQuery.Holds (dataPart "rename-box") ]
        , test "closes the box for good when the stack it is on goes" <|
            \_ ->
                apply [ pressStack, typed "draft", TestPage.boardLoaded (boardOf 2 [ fonts ] [] []) ] (loaded threads)
                    |> Expect.all
                        [ \_ -> apply [ pressStack ] (loaded threads) |> boxes 1
                        , boxes 0
                        , apply [ TestPage.boardLoaded (named 3 "Fix fonts") ] >> boxes 0
                        ]
        , test "closes the box for good when the Work line it is on goes" <|
            \_ ->
                apply [ pressLine, typed "draft", TestPage.boardLoaded (boardOf 2 [] [] []) ] onLine
                    |> Expect.all
                        [ \_ -> apply [ pressLine ] onLine |> boxes 1
                        , boxes 0
                        , counted [ dataPiece "work-session" ] 0
                        , apply [ TestPage.boardLoaded (boardOf 3 [ fonts ] [] []) ] >> boxes 0
                        ]
        , test "puts a new line last in the page and places it by CSS order, so that the box keeps the cursor" <|
            \_ ->
                loadedOn (onWork False) (boardOf 1 [ { fonts | name = "Zed" } ] [] [])
                    |> apply [ pressLine, TestPage.boardLoaded (boardOf 2 [ { fonts | name = "Zed" }, amy, { fonts | session = "s3", name = "Max" } ] [] []) ]
                    |> Expect.all
                        [ viewing >> Query.find [ dataPiece "work-project" ] >> Query.findAll [ Selector.style "order" "0", Selector.containing [ dataPart "label", Selector.exactText "Amy" ] ] >> Query.count (Expect.equal 1)
                        , counted [ Selector.style "order" "1", Selector.containing [ dataPart "label", Selector.exactText "Max" ] ] 1
                        , counted [ Selector.style "order" "2", Selector.containing [ dataPart "rename-box" ] ] 1
                        , viewing >> Query.findAll [ dataPiece "work-session" ] >> Query.index 0 >> Query.has [ dataPart "rename-box" ]
                        ]
        ]


refusal : Test
refusal =
    describe "a rename docket refuses"
        [ test "shows on the stack the old name, why, and what was typed, with no mark of not sent" <|
            \_ ->
                apply [ TestPage.boardLoaded (boardOf 1 [] [ thread "s1" "Fix fonts" ] []), refused 1 "session s1 has ended" ] renamed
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
                apply [ refused 1 "no", TestPage.boardLoaded (named 2 "Fix fonts"), pressStack, Page.RenameMsg Rename.RenameCancelled ] renamed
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
                apply [ pressStack, typed "Beads order", submit, Page.RenameMsg (Rename.RenamePressed "s2" ""), typed "Scheduler", submit, refused 1 "no" ]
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
                                    , viewing >> Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "name" ] >> Query.has [ Selector.exactText "shop" ]
                                    , lineName "Fix fonts"
                                    , line >> refusedFor "unknown session s1"
                                    , counted [ dataPart "rename-button" ] 0
                                    ]
                )
                [ ( "when it goes before the refusal", [ TestPage.boardLoaded (boardOf 2 [] [] []), refused 1 "unknown session s1" ] )
                , ( "when it goes after the refusal", [ refused 1 "unknown session s1", TestPage.boardLoaded (boardOf 2 [] [] []) ] )
                , ( "when it stops running and is held with no cards", [ refused 1 "unknown session s1", TestPage.boardLoaded (boardOf 2 [] [ cardless ] []) ] )
                ]
            )
        , test "under the session's former id shows on the line of the one that runs now" <|
            \_ ->
                apply
                    [ pressLine
                    , typed "Beads order"
                    , submit
                    , refused 1 "no"
                    , TestPage.boardLoaded (boardOf 2 [ { fonts | session = "s9", formerly = [ "s1" ] } ] [] [])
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
                        [ \m -> Main.requestsFor m (Page.ThreadsMsg Threads.UndoKeyed) |> Expect.equal []
                        , apply [ Page.ThreadsMsg Threads.UndoKeyed ]
                            >> Expect.all
                                [ stackName "Beads order"
                                , \m -> Main.requestsFor m (landed 1 2) |> TestPage.sameRequests [ Requests.boardRequest "page-1" 1 Nothing ]
                                ]
                        ]
        , test "passes over a rename docket has taken and takes back the card the board offers" <|
            \_ ->
                let
                    offered : Snapshot.Snapshot
                    offered =
                        { threads | undo = Just "card-of-s1" }
                in
                apply [ pressStack, typed "Beads order", submit, landed 1 2 ] (loaded offered)
                    |> Expect.all
                        [ \m -> Main.requestsFor m (Page.ThreadsMsg Threads.UndoKeyed) |> TestPage.sameRequests [ Requests.undoRequest "page-1" (changeId 2) "card-of-s1" ]
                        , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> stackName "Beads order"
                        ]
        ]


keeping : Test
keeping =
    describe "what a page keeps"
        [ test "over a reload, a rename not yet sent shows its name as not sent yet" <|
            \_ ->
                reloaded [ pressStack, typed "Beads order", submit ]
                    |> apply [ TestPage.boardLoaded threads ]
                    |> Expect.all
                        [ stackName "Beads order"
                        , stack >> Query.find [ dataPart "unsent" ] >> Query.has [ Selector.exactText "Not sent yet" ]
                        , apply [ landed 1 2 ] >> counted [ dataPart "unsent" ] 0
                        ]
        , test "over a reload, a rename still to be sent that docket then refuses shows the refusal" <|
            \_ ->
                reloaded [ pressStack, typed "Beads order", submit ]
                    |> apply [ TestPage.boardLoaded threads, refused 1 "no" ]
                    |> Expect.all [ stackName "Fix fonts", stack >> refusedFor "no" ]
        , test "over a reload, a refusal is gone" <|
            \_ ->
                reloaded [ pressStack, typed "Beads order", submit, refused 1 "no" ]
                    |> apply [ TestPage.boardLoaded threads ]
                    |> Expect.all [ stackName "Fix fonts", counted [ dataPart "rename-refused" ] 0 ]
        , describe "in its saved model, as a report carries it"
            (List.map
                (\( name, saved, want ) ->
                    test name <|
                        \_ ->
                            saved
                                |> Page.encodeModel
                                |> Decode.decodeValue Page.modelDecoder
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
                    |> Page.encodeModel
                    |> Expect.all
                        [ Decode.decodeValue (Decode.keyValuePairs Decode.value)
                            >> Result.map (List.map Tuple.first >> List.filter (String.toLower >> String.contains "rename"))
                            >> Expect.equal (Ok [])
                        , Decode.decodeValue Page.modelDecoder
                            >> Result.map (stackName "Fix fonts")
                            >> Result.withDefault (Expect.fail "the saved model does not decode")
                        ]
        ]



-- THE SNAPSHOT


fonts : Snapshot.Running
fonts =
    let
        base : Snapshot.Running
        base =
            Fixtures.running "s1"
    in
    { base | name = "Fix fonts", project = "shop", takesMessages = True }


amy : Snapshot.Running
amy =
    { fonts | session = "s2", name = "Amy" }


{-| A session with one open thread, whose card has an id of its own.
-}
thread : String -> String -> Snapshot.Session
thread id name =
    let
        card : Snapshot.Card
        card =
            Fixtures.card

        base : Snapshot.Session
        base =
            Fixtures.session [ { card | id = "card-of-" ++ id } ]
    in
    { base | session = id, project = "/w/shop", name = Just name }


{-| s1 as a snapshot holds it with no card left.
-}
cardless : Snapshot.Session
cardless =
    let
        base : Snapshot.Session
        base =
            thread "s1" "Fix fonts"
    in
    { base | cards = [] }


unit : Snapshot.Unit
unit =
    Fixtures.unitIn "shop" "s1" "dk-1"


unitOf : String -> String -> Snapshot.Unit
unitOf session name =
    { unit | unit = "dk-" ++ session, session = session, sessionName = name }


boardOf : Int -> List Snapshot.Running -> List Snapshot.Session -> List Snapshot.Unit -> Snapshot.Snapshot
boardOf seq running sessions units =
    { emptyBoard | seq = seq, running = running, units = units, sessions = sessions }


{-| s1 with its thread, called this.
-}
named : Int -> String -> Snapshot.Snapshot
named seq name =
    boardOf seq [ { fonts | name = name } ] [ thread "s1" name ] []


threads : Snapshot.Snapshot
threads =
    named 1 "Fix fonts"



-- THE PAGE


onPage : String -> Bool -> Page.Model
onPage screen touch =
    Main.init { flags | page = "page-1", view = screen, touch = touch }
        |> Tuple.first


onThreads : Bool -> Page.Model
onThreads =
    onPage "board"


onWork : Bool -> Page.Model
onWork =
    onPage "work"


loadedOn : Page.Model -> Snapshot.Snapshot -> Page.Model
loadedOn model shown =
    apply [ TestPage.boardLoaded shown ] model


{-| The Threads section on a computer, showing this snapshot.
-}
loaded : Snapshot.Snapshot -> Page.Model
loaded =
    loadedOn (onThreads False)


{-| The Work section with s1's line and no thread.
-}
onLine : Page.Model
onLine =
    loadedOn (onWork False) (boardOf 1 [ fonts ] [] [])


{-| The Threads section after s1 was renamed to "Beads order" on its stack.
-}
renamed : Page.Model
renamed =
    apply [ pressStack, typed "Beads order", submit ] (loaded threads)


pressStack : Page.Msg
pressStack =
    Page.RenameMsg (Rename.RenamePressed "s1" "")


pressLine : Page.Msg
pressLine =
    Page.RenameMsg (Rename.RenamePressed "s1" "shop")


typed : String -> Page.Msg
typed =
    Rename.RenameTyped >> Page.RenameMsg


submit : Page.Msg
submit =
    Page.RenameMsg Rename.RenameSubmitted


landed : Int -> Int -> Page.Msg
landed n seq =
    TestPage.replyLanded (changeId n) seq


refused : Int -> String -> Page.Msg
refused n why =
    TestPage.replyRefused (changeId n) why


{-| A Threads page loaded anew, finding what these messages left in storage.
-}
reloaded : List Page.Msg -> Page.Model
reloaded msgs =
    let
        held : List Encode.Value
        held =
            List.foldl
                (\msg ( model, stored ) -> ( apply [ msg ] model, List.foldl TestPage.storageWrite stored (Main.unsentWritesFor model msg) ))
                ( loaded threads, [] )
                msgs
                |> Tuple.second
    in
    Main.init { flags | page = "page-2", unsent = Just (Encode.encode 0 (Encode.list identity held)) }
        |> Tuple.first



-- REQUESTS


changeId : Int -> String
changeId n =
    "page-1:" ++ String.fromInt n


renameRequest : Int -> String -> String -> Requests.Request
renameRequest n session name =
    { method = "POST"
    , url = "/api/sessions/" ++ session ++ "/name"
    , headers = [ ( "Docket-Page", "page-1" ), ( "Docket-Change", changeId n ) ]
    , body = Just (Encode.object [ ( "name", Encode.string name ) ])
    , timeout = Just 10000
    }



-- THE VIEW


stack : Page.Model -> Query.Single Page.Msg
stack =
    viewing >> Query.find [ Selector.id "stack-s1" ]


{-| The first Work line.
-}
line : Page.Model -> Query.Single Page.Msg
line =
    viewing >> Query.findAll [ dataPiece "work-session" ] >> Query.index 0


stackName : String -> Page.Model -> Expectation
stackName name =
    stack >> Query.find [ dataPart "session" ] >> Query.has [ Selector.exactText name ]


lineName : String -> Page.Model -> Expectation
lineName name =
    line >> Query.find [ dataPart "label" ] >> Query.has [ Selector.exactText name ]


counted : List Selector -> Int -> Page.Model -> Expectation
counted selectors want =
    viewing >> Query.findAll selectors >> Query.count (Expect.equal want)


boxes : Int -> Page.Model -> Expectation
boxes =
    counted [ dataPart "rename-box" ]


boxHolds : String -> Page.Model -> Expectation
boxHolds text =
    viewing
        >> Query.find [ dataPart "rename-box" ]
        >> Query.find [ Selector.tag "input" ]
        >> Query.has [ Selector.attribute (Html.Attributes.value text) ]


{-| How many times the open box says that the name is too long.
-}
tooLong : Int -> Page.Model -> Expectation
tooLong times =
    viewing
        >> Query.find [ dataPart "rename-box" ]
        >> Query.findAll [ Selector.exactText "at most 100 characters" ]
        >> Query.count (Expect.equal times)


refusedFor : String -> Query.Single Page.Msg -> Expectation
refusedFor why =
    Query.find [ dataPart "rename-refused" ] >> Query.has [ Selector.text ("Not renamed: " ++ why) ]


aria : String -> Selector
aria name =
    Selector.attribute (Html.Attributes.attribute "aria-label" name)
