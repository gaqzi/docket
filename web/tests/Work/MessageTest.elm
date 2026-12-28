module Work.MessageTest exposing (suite)

{-| Writing to a session from its line on the Work section: the button, the box,
what stands under the line once sent, and what a new snapshot, a reload and a
restored page leave of it.

Session s1 "Fix fonts" runs in project "shop", with docket on and no threads.

-}

import Connection.Requests as Requests
import Expect exposing (Expectation)
import Fixtures exposing (emptyBoard, emptyUnit)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.HeldShift as HeldShift
import Main
import Page.Page as Page
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.Threads as Threads
import Work.WorkSection as WorkSection


suite : Test
suite =
    describe "sending a message to a session"
        [ button
        , box
        , sending
        , severalBoxes
        , newBoards
        , states
        , lostReply
        , dismissing
        , keeping
        , ordering
        ]


button : Test
button =
    describe "the Message button"
        [ test "is only on the line of a running session that takes messages, named for it" <|
            \_ ->
                loaded
                    (boardOf 1
                        [ fonts, { fonts | session = "s2", name = "Deaf", takesMessages = False } ]
                        []
                        [ unitOf "s3" "Gone", unitOf "" "" ]
                    )
                    |> buttonsAre [ "Message Fix fonts" ]
        , test "a press sends MessagePressed with the session and the project of the line" <|
            \_ ->
                start
                    |> viewing
                    |> Query.find [ dataPart "message-button" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.WorkSectionMsg (WorkSection.MessagePressed "s1" "shop"))
        ]


box : Test
box =
    describe "the message box"
        [ test "a press opens an empty box named for the session, and takes the button away" <|
            \_ ->
                apply [ press ] start
                    |> Expect.all
                        [ boxHolds "s1" ""
                        , viewing >> Query.find [ Selector.id "message-box-s1" ] >> Query.has [ aria "Message to Fix fonts" ]
                        , buttonsAre []
                        ]
        , describe "a control of the box produces its message"
            (List.map
                (\( name, control, ( event, msg ) ) ->
                    test name <|
                        \_ ->
                            apply [ press ] start
                                |> viewing
                                |> Query.find [ dataPart "message-box" ]
                                |> Query.find control
                                |> Event.simulate event
                                |> Event.expect msg
                )
                [ ( "typing", [ Selector.tag "textarea" ], ( Event.input "go on", Page.WorkSectionMsg (WorkSection.MessageTyped "s1" "go on") ) )
                , ( "Send", [ dataPart "send" ], ( Event.click, Page.WorkSectionMsg (WorkSection.MessageSubmitted "s1") ) )
                , ( "Cancel", [ dataPart "cancel" ], ( Event.click, Page.WorkSectionMsg (WorkSection.MessageCancelled "s1") ) )
                ]
            )
        , test "Enter on a computer submits and Shift+Enter is left to make a new line" <|
            \_ ->
                apply [ press ] start
                    |> Expect.all
                        [ TestPage.onBox "message-box-s1" (TestPage.keyDown "Enter" False) >> Expect.equal (Ok (Page.WorkSectionMsg (WorkSection.MessageSubmitted "s1")))
                        , TestPage.onBox "message-box-s1" (TestPage.keyDown "Enter" True) >> Expect.err
                        ]
        , describe "Enter on a phone"
            (List.map
                (\( name, msgs, want ) ->
                    test name <|
                        \_ ->
                            apply (press :: msgs) (loadedOn phone running1)
                                |> TestPage.onBox "message-box-s1" (TestPage.keyDown "Enter" True)
                                |> Expect.equal want
                )
                [ ( "submits though the keyboard turned Shift on by itself", [], Ok (Page.WorkSectionMsg (WorkSection.MessageSubmitted "s1")) )
                , ( "submits once the text changed after a press of Shift", [ Page.HeldShiftMsg (HeldShift.ShiftPressed "s1"), Page.HeldShiftMsg (HeldShift.ShiftReleased "s1"), typed "a" ], Ok (Page.WorkSectionMsg (WorkSection.MessageSubmitted "s1")) )
                ]
            )
        , test "Enter on a phone after a press of Shift does not submit" <|
            \_ ->
                apply [ press, Page.HeldShiftMsg (HeldShift.ShiftPressed "s1"), Page.HeldShiftMsg (HeldShift.ShiftReleased "s1") ] (loadedOn phone running1)
                    |> TestPage.onBox "message-box-s1" (TestPage.keyDown "Enter" True)
                    |> Expect.err
        , test "a second press for a session with an open box opens no second box" <|
            \_ ->
                apply [ press, typed "a", press ] start
                    |> Expect.all
                        [ boxes 1
                        , boxHolds "s1" "a"
                        ]
        , test "Cancel closes the box, sends nothing, brings the button back and drops the text" <|
            \_ ->
                apply [ press, typed "a" ] start
                    |> withMsg (Page.WorkSectionMsg (WorkSection.MessageCancelled "s1"))
                        (\msg m ->
                            Expect.all
                                [ \_ -> Main.requestsFor m msg |> Expect.equal []
                                , \_ -> apply [ msg ] m |> Expect.all [ boxes 0, buttonsAre [ "Message Fix fonts" ], messages 0 ]
                                , \_ -> apply [ msg, press ] m |> boxHolds "s1" ""
                                ]
                                ()
                        )
        , test "the box of a press on a line in a second project opens under that line" <|
            \_ ->
                loaded (boardOf 1 [ fonts ] [] [ unitOf "s1" "Fix fonts", { unit | project = "till", unit = "dk-2" } ])
                    |> apply [ Page.WorkSectionMsg (WorkSection.MessagePressed "s1" "till") ]
                    |> viewing
                    |> Query.findAll [ dataPiece "work-project" ]
                    |> Query.index 1
                    |> Query.has [ Selector.id "message-box-s1" ]
        , describe "its text stays"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply ([ press, typed "draft" ] ++ msgs) start
                                |> boxHolds "s1" "draft"
                )
                [ ( "over folding and unfolding its project", [ Page.WorkSectionMsg (WorkSection.ProjectToggled "shop"), Page.WorkSectionMsg (WorkSection.ProjectToggled "shop") ] )
                , ( "over going to another tab and back", [ Page.TabOpened "backlog", Page.TabOpened "work" ] )
                ]
            )
        ]


sending : Test
sending =
    describe "submitting the box"
        [ test "opening, typing in and sending a box leaves the active card as it was" <|
            \_ ->
                let
                    threads : Snapshot.Session
                    threads =
                        Fixtures.session [ Fixtures.card, secondCard ]

                    onSecond : Page.Model
                    onSecond =
                        loaded (boardOf 1 [ fonts ] [ { threads | session = "s1" } ] [])
                            |> apply [ Page.ThreadsMsg (Threads.CardFocused "c2") ]
                in
                onSecond
                    |> Expect.all
                        [ apply [ press ] >> focusAndTyping >> Expect.equal (Ok ( Just "c2", Nothing ))
                        , apply [ press, typed "go" ] >> focusAndTyping >> Expect.equal (Ok ( Just "c2", Nothing ))
                        , apply [ press, typed "go", submit ] >> focusAndTyping >> Expect.equal (Ok ( Just "c2", Nothing ))
                        ]
        , test "posts one request with the text as typed" <|
            \_ ->
                apply [ press, typed "  Continue\nwith the tests " ] start
                    |> withMsg submit
                        (\msg m ->
                            Main.requestsFor m msg
                                |> TestPage.sameRequests [ messageRequest 1 "s1" "  Continue\nwith the tests " ]
                        )
        , test "closes the box and shows the message at once as not sent yet" <|
            \_ ->
                apply [ press, typed "Continue\nwith the tests", submit ] start
                    |> Expect.all
                        [ boxes 0
                        , buttonsAre [ "Message Fix fonts" ]
                        , messages 1
                        , messageReads 0 "Continue\nwith the tests" unsentState
                        ]
        , describe "blank text sends nothing and leaves the box"
            (List.map
                (\( name, text ) ->
                    test name <|
                        \_ ->
                            apply [ press, typed text ] start
                                |> withMsg submit
                                    (\msg m ->
                                        Expect.all
                                            [ \_ -> Main.requestsFor m msg |> Expect.equal []
                                            , \_ -> apply [ msg ] m |> Expect.all [ boxHolds "s1" text, messages 0 ]
                                            ]
                                            ()
                                    )
                )
                [ ( "with nothing typed", "" )
                , ( "with white space only", " \n\t " )
                ]
            )
        ]


severalBoxes : Test
severalBoxes =
    describe "with a box open on each of two sessions"
        [ test "submitting one posts its own text and leaves the other" <|
            \_ ->
                both
                    |> withMsg submit
                        (\msg m ->
                            Expect.all
                                [ \_ -> Main.requestsFor m msg |> TestPage.sameRequests [ messageRequest 1 "s1" "one" ]
                                , \_ -> apply [ msg ] m |> Expect.all [ boxes 1, boxHolds "s2" "two" ]
                                ]
                                ()
                        )
        , test "cancelling one leaves the other" <|
            \_ ->
                apply [ Page.WorkSectionMsg (WorkSection.MessageCancelled "s2") ] both
                    |> Expect.all [ boxes 1, boxHolds "s1" "one" ]
        ]


newBoards : Test
newBoards =
    describe "a later board"
        [ describe "that gives the session a new id"
            [ test "leaves the box, its text and its key on the line, which has no button" <|
                \_ ->
                    apply [ press, typed "draft", TestPage.boardLoaded (renewed 2) ] start
                        |> Expect.all [ lines 1, boxHolds "s1" "draft", buttonsAre [] ]
            , test "sends what is submitted to the new id" <|
                \_ ->
                    apply [ press, typed "go", TestPage.boardLoaded (renewed 2) ] start
                        |> withMsg submit
                            (\msg m -> Main.requestsFor m msg |> TestPage.sameRequests [ messageRequest 1 "s3" "go" ])
            , test "sends a message not yet sent to the new id under its change id" <|
                \_ ->
                    apply [ press, typed "go", submit, TestPage.replyFailed "page-1:1", TestPage.boardLoaded (renewed 2) ] start
                        |> (\m -> Main.requestsFor m Page.RetryTicked)
                        |> TestPage.sameRequests [ messageRequest 1 "s3" "go" ]
            , test "moves a refused message to the running line" <|
                \_ ->
                    apply [ press, typed "go", submit, refused 1 "unknown session s1", TestPage.boardLoaded (renewed 2) ] start
                        |> Expect.all
                            [ lines 1
                            , buttonsAre [ "Message Fix fonts" ]
                            , messageReads 0 "go" (refusedState "unknown session s1")
                            ]
            ]
        , describe "without the session or its line"
            [ test "keeps the line for the open box, with its text and no button" <|
                \_ ->
                    apply [ press, typed "draft", TestPage.boardLoaded (gone 2) ] start
                        |> Expect.all
                            [ lineIn "shop" "Fix fonts"
                            , boxHolds "s1" "draft"
                            , buttonsAre []
                            , noAgents 0
                            ]
            , test "keeps it under the name and project the line was last shown with" <|
                \_ ->
                    apply [ press, TestPage.boardLoaded (boardOf 2 [ { fonts | name = "Fix icons", project = "till" } ] [] []), TestPage.boardLoaded (gone 3) ] start
                        |> lineIn "till" "Fix icons"
            , test "drops the line once the box is cancelled, and then says no agents are at work" <|
                \_ ->
                    apply [ press, TestPage.boardLoaded (gone 2) ] start
                        |> Expect.all
                            [ lines 1
                            , apply [ Page.WorkSectionMsg (WorkSection.MessageCancelled "s1") ] >> Expect.all [ lines 0, noAgents 1 ]
                            ]
            , test "keeps the line for a message refused there, until Dismiss" <|
                \_ ->
                    apply [ press, typed "go", TestPage.boardLoaded (gone 2), submit, refused 1 "session s1 has ended" ] start
                        |> Expect.all
                            [ lineIn "shop" "Fix fonts"
                            , messageReads 0 "go" (refusedState "session s1 has ended")
                            , noAgents 0
                            ]
            , test "keeps the line of a session that did not run, and whose unit goes, in that unit's project" <|
                \_ ->
                    loaded (withUnits [ { unit | project = "blog" } ] (withMessage 1 [] "Skip the docs"))
                        |> apply [ TestPage.boardLoaded (withMessage 2 [] "Skip the docs") ]
                        |> lineIn "blog" "Fix fonts"
            , test "keeps it in the last shown project when a session that did not run loses units in two one by one" <|
                \_ ->
                    let
                        till : Snapshot.Unit
                        till =
                            { unit | project = "till", unit = "dk-2" }
                    in
                    loaded (withUnits [ { unit | project = "blog" }, till ] (withMessage 1 [] "Skip the docs"))
                        |> apply
                            [ TestPage.boardLoaded (withUnits [ till ] (withMessage 2 [] "Skip the docs"))
                            , TestPage.boardLoaded (withMessage 3 [] "Skip the docs")
                            ]
                        |> lineIn "till" "Fix fonts"
            , test "keeps the line for a message docket holds, under the project it was last shown in" <|
                \_ ->
                    apply [ TestPage.boardLoaded (withMessage 2 [] "Skip the docs") ] start
                        |> Expect.all
                            [ lineIn "shop" "Fix fonts"
                            , messageReads 0 "Skip the docs" (goneState "not picked up, the session has ended")
                            , buttonsAre []
                            , noAgents 0
                            ]
            ]
        ]


states : Test
states =
    describe "a message under the line"
        [ describe "that docket holds"
            (List.map
                (\( name, shown, want ) ->
                    test name <|
                        \_ ->
                            loaded shown
                                |> Expect.all [ messages 1, messageReads 0 "Skip the docs" want ]
                )
                [ ( "for a session that takes messages is not picked up yet, with no Dismiss"
                  , withMessage 1 [ fonts ] "Skip the docs"
                  , waitingState "not picked up yet"
                  )
                , ( "for a session that no longer runs says it has ended, with Dismiss"
                  , withMessage 1 [] "Skip the docs"
                  , goneState "not picked up, the session has ended"
                  )
                , ( "for a session with a successor says it was replaced, with Dismiss"
                  , replaced (withMessage 1 [] "Skip the docs")
                  , goneState "not picked up, the session was replaced"
                  )
                ]
            )
        , test "that docket refused says why, with Dismiss" <|
            \_ ->
                apply [ press, typed "go", submit, refused 1 "unknown session s1" ] start
                    |> messageReads 0 "go" (refusedState "unknown session s1")
        ]


lostReply : Test
lostReply =
    describe "a message docket took and whose reply was lost"
        [ test "stands once, as docket's, is gone once claimed, and is still sent again" <|
            \_ ->
                let
                    lost : Page.Model
                    lost =
                        apply [ press, typed "go", submit, TestPage.replyFailed "page-1:1" ] start

                    held : Page.Model
                    held =
                        apply [ TestPage.boardLoaded (withMessageSent "page-1:1" 2 [ fonts ] "go") ] lost

                    claimed : Page.Model
                    claimed =
                        apply [ TestPage.boardLoaded (boardOf 3 [ fonts ] [] []) ] held
                in
                Expect.all
                    [ \_ -> held |> Expect.all [ messages 1, messageReads 0 "go" (waitingState "not picked up yet") ]
                    , \_ -> messages 0 claimed
                    , \_ -> Main.requestsFor claimed Page.RetryTicked |> TestPage.sameRequests [ messageRequest 1 "s1" "go" ]
                    ]
                    ()
        ]


dismissing : Test
dismissing =
    describe "Dismiss"
        [ test "on a message of a gone session sends MessagesDismissed with the session" <|
            \_ ->
                ended
                    |> viewing
                    |> Query.find [ dataPart "dismiss" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.WorkSectionMsg (WorkSection.MessagesDismissed "s1"))
        , test "of a gone session's messages posts a remove naming no card" <|
            \_ ->
                ended
                    |> withMsg (Page.WorkSectionMsg (WorkSection.MessagesDismissed "s1"))
                        (\msg m -> Main.requestsFor m msg |> TestPage.sameRequests [ dismissRequest 1 "s1" ])
        , test "of a gone session's messages takes them and the line off at once" <|
            \_ ->
                ended
                    |> Expect.all
                        [ lines 1
                        , apply [ Page.WorkSectionMsg (WorkSection.MessagesDismissed "s1") ] >> Expect.all [ messages 0, lines 0, noAgents 1 ]
                        ]
        , test "refused by docket leaves the message and says why" <|
            \_ ->
                apply [ Page.WorkSectionMsg (WorkSection.MessagesDismissed "s1"), refused 1 "no such luck" ] ended
                    |> Expect.all
                        [ messages 1
                        , viewing >> Query.find [ dataPart "message" ] >> Query.find [ dataPart "refused" ] >> Query.has [ Selector.exactText "Not sent: no such luck" ]
                        , viewing >> Query.findAll [ dataPart "dismiss" ] >> Query.count (Expect.equal 1)
                        ]
        , test "on a refused message sends RefusedMessageDismissed with its change" <|
            \_ ->
                apply [ press, typed "go", submit, refused 1 "no" ] start
                    |> viewing
                    |> Query.find [ dataPart "dismiss" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.WorkSectionMsg (WorkSection.RefusedMessageDismissed "page-1:1"))
        , test "of a refused message takes only that one off and sends nothing" <|
            \_ ->
                apply [ press, typed "first", submit, refused 1 "no", press, typed "second", submit, refused 2 "no" ] start
                    |> withMsg (Page.WorkSectionMsg (WorkSection.RefusedMessageDismissed "page-1:1"))
                        (\msg m ->
                            Expect.all
                                [ \_ -> Main.requestsFor m msg |> Expect.equal []
                                , \_ -> apply [ msg ] m |> Expect.all [ messages 1, messageReads 0 "second" (refusedState "no") ]
                                ]
                                ()
                        )
        ]


keeping : Test
keeping =
    describe "what a page keeps"
        [ describe "in its saved model"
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
                [ ( "an open box and its text", apply [ press, typed "draft" ] start, boxHolds "s1" "draft" )
                , ( "where a gone session's line was last shown", ended, lineIn "shop" "Fix fonts" )
                , ( "a message not yet sent", apply [ press, typed "go", submit ] start, messageReads 0 "go" unsentState )
                ]
            )
        , test "a saved model with no box and no message holds neither field and decodes" <|
            \_ ->
                start
                    |> Page.encodeModel
                    |> Expect.all
                        [ Decode.decodeValue (Decode.keyValuePairs Decode.value)
                            >> Result.map (List.map Tuple.first >> List.filter (\name -> name == "messageBoxes" || name == "places"))
                            >> Expect.equal (Ok [])
                        , Decode.decodeValue Page.modelDecoder
                            >> Result.map (buttonsAre [ "Message Fix fonts" ])
                            >> Result.withDefault (Expect.fail "the saved model does not decode")
                        ]
        , test "over a reload, a message not yet sent stands on a line of its own when the session is gone" <|
            \_ ->
                reloaded [ press, typed "go", submit ]
                    |> apply [ TestPage.boardLoaded (gone 1) ]
                    |> Expect.all
                        [ lineIn "shop" "Fix fonts"
                        , messageReads 0 "go" unsentState
                        , boxes 0
                        ]
        , test "over a reload, a message refused before the first whole board stands ahead of one sent after it that docket took" <|
            \_ ->
                let
                    holding : Snapshot.Session
                    holding =
                        Fixtures.session []

                    first : Snapshot.Snapshot
                    first =
                        boardOf 2
                            [ fonts ]
                            [ { holding | session = "s1", messages = [ { batch = "b1", text = "older", change = "" }, { batch = "b2", text = "landed", change = "page-1:2" } ] } ]
                            []
                in
                reloaded [ press, typed "refused", submit, press, typed "landed", submit ]
                    |> apply [ refused 1 "no", TestPage.replyLanded (changeId 2) 2, TestPage.boardLoaded first ]
                    |> Expect.all
                        [ messages 3
                        , messageReads 0 "older" (waitingState "not picked up yet")
                        , messageReads 1 "refused" (refusedState "no")
                        , messageReads 2 "landed" (waitingState "not picked up yet")
                        ]
        , describe "on a page restored from a report, the owner's next change drops the saved message"
            (List.map
                (\( name, msgs, want ) ->
                    test name <|
                        \_ ->
                            apply msgs (restored (apply [ press, typed "old", submit, TestPage.boardLoaded (withMessage 2 [] "held") ] start))
                                |> want
                )
                [ ( "when it is a message"
                  , [ TestPage.boardLoaded (withMessage 3 [ fonts ] "held"), press, typed "new", submit ]
                  , Expect.all [ messages 2, messageReads 1 "new" unsentState ]
                  )
                , ( "when it is a Dismiss"
                  , [ Page.WorkSectionMsg (WorkSection.MessagesDismissed "s1") ]
                  , messages 0
                  )
                ]
            )
        ]


ordering : Test
ordering =
    describe "the order of the Work tab"
        [ test "with a box open, new lines go last in the page and are placed by CSS order" <|
            \_ ->
                apply [ Page.WorkSectionMsg (WorkSection.MessagePressed "s1" "shop"), TestPage.boardLoaded (boardOf 2 [ zed, amy, maxine ] [] []) ] (loaded (boardOf 1 [ zed ] [] []))
                    |> Expect.all
                        [ labelsAre [ "Zed", "Amy", "Max" ]
                        , placedAt "1" [ Selector.containing [ dataPart "label", Selector.exactText "Max" ] ]
                        , placedAt "2" [ Selector.containing [ dataPart "label", Selector.exactText "Zed" ] ]
                        ]
        , test "with a box open, a new project goes last in the page and is placed by CSS order" <|
            \_ ->
                apply [ press, TestPage.boardLoaded (boardOf 2 [ fonts, { amy | project = "blog" } ] [] []) ] start
                    |> Expect.all
                        [ projectsAre [ "shop", "blog" ]
                        , placedAt "0" [ Selector.containing [ dataPart "name", Selector.exactText "blog" ] ]
                        , placedAt "1" [ Selector.containing [ dataPart "name", Selector.exactText "shop" ] ]
                        ]
        , test "with no box open, the page holds the lines in the order shown" <|
            \_ ->
                apply [ Page.WorkSectionMsg (WorkSection.MessagePressed "s1" "shop"), TestPage.boardLoaded (boardOf 2 [ zed, amy ] [] []), Page.WorkSectionMsg (WorkSection.MessageCancelled "s1") ] (loaded (boardOf 1 [ zed ] [] []))
                    |> labelsAre [ "Amy", "Zed" ]
        , test "the line of an open box keeps its place in the page when its session gets a new id" <|
            \_ ->
                apply
                    [ Page.WorkSectionMsg (WorkSection.MessagePressed "s2" "shop")
                    , TestPage.boardLoaded (boardOf 2 [ zed, { amy | session = "s4", formerly = [ "s2" ] } ] [] [])
                    ]
                    (loaded (boardOf 1 [ zed, amy ] [] []))
                    |> Expect.all [ labelsAre [ "Amy", "Zed" ], boxHolds "s2" "" ]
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


maxine : Snapshot.Running
maxine =
    { fonts | session = "s3", name = "Max" }


zed : Snapshot.Running
zed =
    { fonts | name = "Zed" }


unit : Snapshot.Unit
unit =
    { emptyUnit
        | project = "shop"
        , step = ""
        , session = "s1"
        , sessionName = "Fix fonts"
    }


unitOf : String -> String -> Snapshot.Unit
unitOf session name =
    { unit | unit = "dk-" ++ session, session = session, sessionName = name }


boardOf : Int -> List Snapshot.Running -> List Snapshot.Session -> List Snapshot.Unit -> Snapshot.Snapshot
boardOf seq running sessions units =
    { emptyBoard | seq = seq, running = running, units = units, sessions = sessions }


running1 : Snapshot.Snapshot
running1 =
    boardOf 1 [ fonts ] [] []


renewed : Int -> Snapshot.Snapshot
renewed seq =
    boardOf seq [ { fonts | session = "s3", formerly = [ "s1" ] } ] [] []


gone : Int -> Snapshot.Snapshot
gone seq =
    boardOf seq [] [] []


{-| The snapshot with a message docket holds for s1.
-}
withMessage : Int -> List Snapshot.Running -> String -> Snapshot.Snapshot
withMessage =
    withMessageSent ""


{-| The same, the message sent with this change id.
-}
withMessageSent : String -> Int -> List Snapshot.Running -> String -> Snapshot.Snapshot
withMessageSent change seq running text =
    let
        base : Snapshot.Session
        base =
            Fixtures.session []
    in
    boardOf seq running [ { base | session = "s1", project = "/w/other", messages = [ { batch = "b1", text = text, change = change } ] } ] []


withUnits : List Snapshot.Unit -> Snapshot.Snapshot -> Snapshot.Snapshot
withUnits units shown =
    { shown | units = units }


replaced : Snapshot.Snapshot -> Snapshot.Snapshot
replaced shown =
    { shown | sessions = List.map (\s -> { s | replacedBy = Just "s9" }) shown.sessions }



-- THE PAGE


secondCard : Snapshot.Card
secondCard =
    let
        base : Snapshot.Card
        base =
            Fixtures.card
    in
    { base | id = "c2" }


focusAndTyping : Page.Model -> Result Decode.Error ( Maybe String, Maybe String )
focusAndTyping model =
    Page.encodeModel model
        |> Decode.decodeValue
            (Decode.map2 Tuple.pair
                (Decode.field "focused" (Decode.nullable Decode.string))
                (Decode.field "typing" (Decode.nullable Decode.string))
            )


onWork : Bool -> Page.Model
onWork touch =
    Main.init { flags | page = "page-1", view = "work", touch = touch }
        |> Tuple.first


phone : Page.Model
phone =
    onWork True


loadedOn : Page.Model -> Snapshot.Snapshot -> Page.Model
loadedOn model shown =
    apply [ TestPage.boardLoaded shown ] model


loaded : Snapshot.Snapshot -> Page.Model
loaded =
    loadedOn (onWork False)


start : Page.Model
start =
    loaded running1


{-| s1's line kept for the message it did not pick up.
-}
ended : Page.Model
ended =
    apply [ TestPage.boardLoaded (withMessage 2 [] "Skip the docs") ] (loaded (withMessage 1 [ fonts ] "Skip the docs"))


both : Page.Model
both =
    apply
        [ press
        , typed "one"
        , Page.WorkSectionMsg (WorkSection.MessagePressed "s2" "shop")
        , Page.WorkSectionMsg (WorkSection.MessageTyped "s2" "two")
        ]
        (loaded (boardOf 1 [ fonts, amy ] [] []))


press : Page.Msg
press =
    Page.WorkSectionMsg (WorkSection.MessagePressed "s1" "shop")


typed : String -> Page.Msg
typed =
    WorkSection.MessageTyped "s1" >> Page.WorkSectionMsg


submit : Page.Msg
submit =
    Page.WorkSectionMsg (WorkSection.MessageSubmitted "s1")


refused : Int -> String -> Page.Msg
refused n why =
    TestPage.replyRefused (changeId n) why


withMsg : Page.Msg -> (Page.Msg -> Page.Model -> Expectation) -> Page.Model -> Expectation
withMsg msg want model =
    want msg model


{-| A page loaded anew, finding what these messages left in storage.
-}
reloaded : List Page.Msg -> Page.Model
reloaded msgs =
    let
        held : List Encode.Value
        held =
            List.foldl
                (\msg ( model, stored ) -> ( apply [ msg ] model, List.foldl TestPage.storageWrite stored (Main.unsentWritesFor model msg) ))
                ( start, [] )
                msgs
                |> Tuple.second
    in
    Main.init { flags | page = "page-2", view = "work", unsent = Just (Encode.encode 0 (Encode.list identity held)) }
        |> Tuple.first


{-| A page that restored the report this page filed.
-}
restored : Page.Model -> Page.Model
restored saved =
    Main.init { flags | report = Just "r1", view = "work" }
        |> Tuple.first
        |> apply [ Page.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just saved }) ]



-- REQUESTS


changeId : Int -> String
changeId n =
    "page-1:" ++ String.fromInt n


post : Int -> String -> Encode.Value -> Requests.Request
post n url body =
    { method = "POST"
    , url = url
    , headers = [ ( "Docket-Page", "page-1" ), ( "Docket-Change", changeId n ) ]
    , body = Just body
    , timeout = Just 10000
    }


messageRequest : Int -> String -> String -> Requests.Request
messageRequest n session text =
    post n ("/api/sessions/" ++ session ++ "/message") (Encode.object [ ( "text", Encode.string text ) ])


dismissRequest : Int -> String -> Requests.Request
dismissRequest n session =
    post n ("/api/sessions/" ++ session ++ "/remove") (Encode.object [ ( "cards", Encode.list Encode.string [] ) ])



-- THE VIEW


counted : List Selector -> Int -> Page.Model -> Expectation
counted selectors want =
    viewing >> Query.findAll selectors >> Query.count (Expect.equal want)


boxes : Int -> Page.Model -> Expectation
boxes =
    counted [ Selector.tag "textarea" ]


messages : Int -> Page.Model -> Expectation
messages =
    counted [ dataPart "message" ]


lines : Int -> Page.Model -> Expectation
lines =
    counted [ dataPiece "work-session" ]


noAgents : Int -> Page.Model -> Expectation
noAgents =
    counted [ Selector.exactText "No agents at work" ]


boxHolds : String -> String -> Page.Model -> Expectation
boxHolds key text =
    viewing >> Query.find [ Selector.id ("message-box-" ++ key) ] >> Query.has [ Selector.attribute (Html.Attributes.value text) ]


{-| The buttons on the page have these accessible names, in order.
-}
buttonsAre : List String -> Page.Model -> Expectation
buttonsAre names =
    viewing
        >> Query.findAll [ dataPart "message-button" ]
        >> Expect.all
            (Query.count (Expect.equal (List.length names))
                :: List.indexedMap (\index name -> Query.index index >> Query.has [ aria name ]) names
            )


{-| The only line stands under this project with this label.
-}
lineIn : String -> String -> Page.Model -> Expectation
lineIn project label =
    Expect.all
        [ lines 1
        , projectsAre [ project ]
        , labelsAre [ label ]
        ]


labelsAre : List String -> Page.Model -> Expectation
labelsAre =
    textsAre [ dataPiece "work-session" ] "label"


projectsAre : List String -> Page.Model -> Expectation
projectsAre =
    textsAre [ dataPiece "work-project" ] "name"


{-| The data-piece elements, in page order, hold these texts in the data-part.
-}
textsAre : List Selector -> String -> List String -> Page.Model -> Expectation
textsAre piece part texts =
    viewing
        >> Query.findAll piece
        >> Expect.all
            (Query.count (Expect.equal (List.length texts))
                :: List.indexedMap
                    (\index text -> Query.index index >> Query.find [ dataPart part ] >> Query.has [ Selector.exactText text ])
                    texts
            )


placedAt : String -> List Selector -> Page.Model -> Expectation
placedAt order holding =
    counted (Selector.style "order" order :: holding) 1


type alias State =
    { part : String
    , words : String
    , dismiss : Int
    }


waitingState : String -> State
waitingState words =
    { part = "message-state", words = words, dismiss = 0 }


goneState : String -> State
goneState words =
    { part = "message-state", words = words, dismiss = 1 }


unsentState : State
unsentState =
    { part = "unsent", words = "Not sent yet", dismiss = 0 }


refusedState : String -> State
refusedState why =
    { part = "refused", words = "Not sent: " ++ why, dismiss = 1 }


messageReads : Int -> String -> State -> Page.Model -> Expectation
messageReads index text state =
    viewing
        >> Query.findAll [ dataPart "message" ]
        >> Query.index index
        >> Expect.all
            [ Query.find [ dataPart "message-text" ] >> Query.has [ Selector.exactText ("Message: " ++ text) ]
            , Query.find [ dataPart state.part ] >> Query.has [ Selector.exactText state.words ]
            , Query.findAll [ dataPart "dismiss" ] >> Query.count (Expect.equal state.dismiss)
            ]


aria : String -> Selector
aria name =
    Selector.attribute (Html.Attributes.attribute "aria-label" name)
