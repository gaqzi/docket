module PriorityTest exposing (suite)

{-| Setting a bead's priority from the backlog. The page is driven as the owner
drives it, by keys and presses, so no message it sends is named here.
-}

import Api
import Board
import Dict
import Expect
import Fixtures
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Set
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, containing, exactText, tag)


suite : Test
suite =
    describe "setting a bead's priority"
        [ choices
        , focusing
        , startForm
        , confirming
        , refusing
        , retrying
        , syncing
        , apart
        , keeping
        ]


choices : Test
choices =
    describe "the choices"
        [ test "p on the focused bead shows 0 to 4 in its row only, its priority the current one" <|
            \_ ->
                three
                    |> focus "al-2"
                    |> key "p"
                    |> Expect.all
                        [ choicesIn (row "al-2") "2"
                        , openChoices 1
                        ]
        , test "a press on a bead's priority button shows its choices, with no bead focused" <|
            \_ ->
                three
                    |> openOn "al-2"
                    |> Expect.all
                        [ choicesIn (row "al-2") "2"
                        , openChoices 1
                        ]
        , describe "a digit sets that priority, closes the choices and shows it as not sent"
            (List.map
                (\setting ->
                    test setting.name <|
                        \_ ->
                            let
                                opened : Main.Model
                                opened =
                                    three |> focus "al-2" |> key "p"
                            in
                            opened
                                |> Expect.all
                                    [ \m -> sentBy setting.digit m |> expectPriority "al-2" setting.priority
                                    , key setting.digit >> openChoices 0
                                    , key setting.digit >> rowShows "al-2" setting.shows True
                                    ]
                )
                [ { name = "the most urgent, 0", digit = "0", priority = 0, shows = "P0" }
                , { name = "the least urgent, 4", digit = "4", priority = 4, shows = "P4" }
                ]
            )
        , test "a press on a choice sets it" <|
            \_ ->
                three
                    |> openOn "al-2"
                    |> Expect.all
                        [ \m -> requestsOfPress (choice "0") m |> expectPriority "al-2" 0
                        , press (choice "0") >> openChoices 0
                        , press (choice "0") >> rowShows "al-2" "P0" True
                        ]
        , test "a digit sets the bead whose choices are open, not the focused one" <|
            \_ ->
                three
                    |> focus "al-1"
                    |> openOn "al-3"
                    |> Expect.all
                        [ \m -> sentBy "1" m |> expectPriority "al-3" 1
                        , key "1" >> rowShows "al-1" "P1" False
                        ]
        , test "choosing the current priority closes the choices and sends nothing" <|
            \_ ->
                three
                    |> focus "al-2"
                    |> key "p"
                    |> Expect.all
                        [ sentBy "2" >> Expect.equal []
                        , key "2" >> openChoices 0
                        , key "2" >> rowShows "al-2" "P2" False
                        ]
        , describe "any other key closes the choices and does nothing else"
            (List.map
                (\other ->
                    test other.name <|
                        \_ ->
                            let
                                before : Main.Model
                                before =
                                    three |> focus "al-2"

                                opened : Main.Model
                                opened =
                                    before |> key "p"
                            in
                            opened
                                |> Expect.all
                                    [ openChoices 1
                                    , sentThrough other.events >> Expect.equal []
                                    , typed other.events >> openChoices 0
                                    , typed other.events >> saved >> Expect.equal (saved before)

                                    -- The saved state leaves out the report box.
                                    , typed other.events >> .reporter >> Expect.equal Nothing
                                    ]
                )
                [ { name = "Escape", events = [ plain "Escape" ] }
                , { name = "5", events = [ plain "5" ] }
                , { name = "j", events = [ plain "j" ] }
                , { name = "p", events = [ plain "p" ] }
                , { name = "x", events = [ plain "x" ] }
                , { name = "? typed with Shift", events = [ shiftDown, chord [ "shiftKey" ] "?" "BODY" False ] }
                , { name = "~ typed with Shift", events = [ shiftDown, chord [ "shiftKey" ] "~" "BODY" False ] }
                ]
            )
        , test "Esc from a field closes the choices and leaves the key list, the bead and the report box open" <|
            \_ ->
                let
                    around : List Main.Msg
                    around =
                        [ Main.KeyListToggled, Main.BeadOpened "al-2" "/w/alpha", Main.ReportOpened ]

                    opened : Main.Model
                    opened =
                        three |> focus "al-2" |> key "p" |> apply around

                    escaped : Main.Model
                    escaped =
                        opened |> keyed (keydown "Escape" "TEXTAREA" False)
                in
                ( viewing opened |> Query.findAll [ part "choices" ], escaped )
                    |> Expect.all
                        [ Tuple.first >> Query.count (Expect.equal 1)
                        , Tuple.second >> openChoices 0
                        , Tuple.second >> saved >> Expect.equal (saved (three |> focus "al-2" |> apply around))
                        , Tuple.second >> .reporter >> Expect.notEqual Nothing
                        ]
        , test "Esc outside a field closes the choices and leaves the bead open" <|
            \_ ->
                let
                    before : Main.Model
                    before =
                        three |> focus "al-2" |> apply [ Main.BeadOpened "al-2" "/w/alpha" ]
                in
                before
                    |> key "p"
                    |> Expect.all
                        [ openChoices 1
                        , key "Escape" >> openChoices 0
                        , key "Escape" >> saved >> Expect.equal (saved before)
                        ]
        , describe "a modifier on its own leaves the choices open, and the digit after it sets the priority"
            (List.map
                (\modifier ->
                    test modifier.name <|
                        \_ ->
                            let
                                opened : Main.Model
                                opened =
                                    three |> focus "al-2" |> key "p"
                            in
                            opened
                                |> Expect.all
                                    [ sentThrough [ modifier.down ] >> Expect.equal []
                                    , typed [ modifier.down ] >> openChoices 1
                                    , sentThrough [ modifier.down, modifier.digit ] >> expectPriority "al-2" 1
                                    , typed [ modifier.down, modifier.digit ] >> openChoices 0
                                    ]
                )
                [ { name = "Shift, held for a digit that needs it", down = shiftDown, digit = chord [ "shiftKey" ] "1" "BODY" False }
                , { name = "AltGraph, held for a digit that needs it", down = plain "AltGraph", digit = plain "1" }
                , { name = "Control, let go before the digit", down = chord [ "ctrlKey" ] "Control" "BODY" False, digit = plain "1" }
                , { name = "Alt, let go before the digit", down = chord [ "altKey" ] "Alt" "BODY" False, digit = plain "1" }
                , { name = "Meta, let go before the digit", down = chord [ "metaKey" ] "Meta" "BODY" False, digit = plain "1" }
                ]
            )
        , describe "no choices open and nothing is sent"
            (List.map
                (\attempt ->
                    test attempt.name <|
                        \_ ->
                            attempt.page
                                |> Expect.all
                                    [ openChoices 0
                                    , rowShows "al-2" "P2" False
                                    ]
                )
                [ { name = "for p with no bead focused", page = three |> key "p" }
                , { name = "for a digit with the choices closed", page = three |> focus "al-2" |> key "1" }
                , { name = "for p repeating while held", page = three |> focus "al-2" |> keyed (keydown "p" "BODY" True) }
                , { name = "for p typed in a text field", page = three |> focus "al-2" |> keyed (keydown "p" "INPUT" False) }
                , { name = "for p on the threads, with a bead still focused on the backlog"
                  , page = three |> focus "al-2" |> apply [ Main.TabOpened "board" ] |> key "p" |> apply [ Main.TabOpened "backlog" ]
                  }
                ]
            )
        , test "? opens the key list after a read drops the bead whose choices were open" <|
            \_ ->
                three
                    |> openOn "al-2"
                    |> apply [ read 2 [ ( "alpha", [ bead "al-1" 1, bead "al-3" 3 ] ) ] ]
                    |> key "?"
                    |> viewing
                    |> Query.findAll [ attribute (Html.Attributes.attribute "data-piece" "key-list") ]
                    |> Query.count (Expect.equal 1)
        , test "a digit typed in a text field is text, not a choice" <|
            \_ ->
                three
                    |> openOn "al-2"
                    |> keyed (keydown "1" "INPUT" False)
                    |> rowShows "al-2" "P2" False
        ]


focusing : Test
focusing =
    describe "the focus on the backlog"
        [ test "a press on a bead's row focuses it and no other" <|
            \_ ->
                three
                    |> focus "al-2"
                    |> focusedIs "al-2" 3
        , describe "j and k go top to bottom as drawn, epic headings included, across projects"
            (List.map
                (\move ->
                    test move.name <|
                        \_ ->
                            keys move.keys grouped
                                |> focusedIs move.want 4
                )
                [ { name = "j with nothing focused takes the first bead", keys = [ "j" ], want = "al-9" }
                , { name = "j goes from the last bead with no epic to the epic's heading", keys = [ "j", "j" ], want = "al-e" }
                , { name = "j goes from the heading to the epic's bead", keys = [ "j", "j", "j" ], want = "al-e.1" }
                , { name = "j goes on into the next project", keys = [ "j", "j", "j", "j" ], want = "be-1" }
                , { name = "j stays on the last bead", keys = [ "j", "j", "j", "j", "j" ], want = "be-1" }
                , { name = "k goes back up", keys = [ "j", "j", "j", "k" ], want = "al-e" }
                , { name = "k stays on the first bead", keys = [ "j", "k" ], want = "al-9" }
                ]
            )
        , describe "with a bead's checkbox focused, as a tick by mouse leaves it, the bead keys work"
            (List.map
                (\( pressedKey, outcome ) ->
                    test pressedKey <|
                        \_ ->
                            three
                                |> focus "al-2"
                                |> keyed (onInput "checkbox" pressedKey)
                                |> outcome
                )
                [ ( "j", focusedIs "al-3" 3 )
                , ( "k", focusedIs "al-1" 3 )
                , ( "p", openChoices 1 )
                ]
            )
        , test "with a radio button focused, j moves no bead focus" <|
            \_ ->
                three
                    |> focus "al-2"
                    |> keyed (onInput "radio" "j")
                    |> focusedIs "al-2" 3
        , test "j takes the first bead after a read drops the focused one" <|
            \_ ->
                three
                    |> focus "al-3"
                    |> apply [ read 2 [ ( "alpha", [ bead "al-1" 1, bead "al-2" 2 ] ) ] ]
                    |> key "j"
                    |> focusedIs "al-1" 2
        , test "a bead two projects list under one id is told apart by its project" <|
            \_ ->
                let
                    opened : Main.Model
                    opened =
                        twins |> press (inProject "beta" >> row "al-1") |> key "p"
                in
                opened
                    |> Expect.all
                        [ viewing >> inProject "beta" >> Query.findAll [ place "focused" ] >> Query.count (Expect.equal 1)
                        , viewing >> inProject "alpha" >> Query.findAll [ place "focused" ] >> Query.count (Expect.equal 0)
                        , viewing >> inProject "beta" >> Query.findAll [ part "choices" ] >> Query.count (Expect.equal 1)
                        , openChoices 1
                        , \m -> List.map .url (sentBy "1" m) |> Expect.equal [ "/api/beads/al-1/priority?project=%2Fw%2Fbeta" ]
                        , key "1" >> viewing >> inProject "beta" >> row "al-1" >> priorityReads "P1" True
                        , key "1" >> viewing >> inProject "alpha" >> row "al-1" >> priorityReads "P2" False
                        ]
        , test "p and a digit set a focused epic's priority, and its group takes its place once confirmed" <|
            \_ ->
                let
                    onEpic : Main.Model
                    onEpic =
                        page [ ( "alpha", [ epic "al-d" 1, epic "al-e" 2 ] ) ] |> keys [ "j", "j", "p" ]

                    ( chosen, change ) =
                        sending "0" onEpic
                in
                onEpic
                    |> Expect.all
                        [ choicesIn (heading "al-e") "2"
                        , sentBy "0" >> expectPriority "al-e" 0
                        , \_ -> chosen |> viewing |> heading "al-e" |> priorityReads "P0" True
                        , \_ -> chosen |> headings [ "al-d", "al-e" ]
                        , \_ -> chosen |> apply [ landed change 5 ] |> headings [ "al-e", "al-d" ]
                        ]
        ]


startForm : Test
startForm =
    describe "bead keys and the start form on the backlog"
        [ describe "typed in the start form, a key does there what it does with no choices open, and nothing to the beads"
            (List.map
                (\attempt ->
                    test attempt.name <|
                        \_ ->
                            let
                                inForm : Main.Model
                                inForm =
                                    attempt.page |> apply attempt.form
                            in
                            ( heard (plain attempt.key) inForm, heard (attempt.typedIn attempt.key) inForm )
                                |> Expect.equal ( attempt.onBody, attempt.inTheForm )
                )
                [ { name = "j on a waiting form does not move the focus", page = three |> focus "al-2", form = startSubmitted, typedIn = onStartForm, key = "j", onBody = [ Main.BeadMoved (inAlpha "al-3") ], inTheForm = [] }
                , { name = "k on a waiting form does not move the focus", page = three |> focus "al-2", form = startSubmitted, typedIn = onStartForm, key = "k", onBody = [ Main.BeadMoved (inAlpha "al-1") ], inTheForm = [] }
                , { name = "p on a waiting form does not open the choices", page = three |> focus "al-2", form = startSubmitted, typedIn = onStartForm, key = "p", onBody = [ Main.ChoicesOpened (inAlpha "al-2") ], inTheForm = [] }
                , { name = "a digit on a waiting form with choices open sets no priority", page = three |> openOn "al-2", form = startSubmitted, typedIn = onStartForm, key = "1", onBody = [ Main.PriorityChosen (inAlpha "al-2") 1 ], inTheForm = [] }
                , { name = "j on a waiting form with choices open does not close them", page = three |> openOn "al-2", form = startSubmitted, typedIn = onStartForm, key = "j", onBody = [ Main.ChoicesClosed ], inTheForm = [] }
                , { name = "Esc on a waiting form with choices open is Esc", page = three |> openOn "al-2", form = startSubmitted, typedIn = onStartForm, key = "Escape", onBody = [ Main.ChoicesClosed ], inTheForm = [ Main.EscapePressed ] }
                , { name = "? on a waiting form with choices open toggles the key list", page = three |> openOn "al-2", form = startSubmitted, typedIn = onStartForm, key = "?", onBody = [ Main.ChoicesClosed ], inTheForm = [ Main.KeyListToggled ] }
                , { name = "~ on a waiting form with choices open opens the report box", page = three |> openOn "al-2", form = startSubmitted, typedIn = onStartForm, key = "~", onBody = [ Main.ChoicesClosed ], inTheForm = [ Main.ReportOpened ] }
                , { name = "a digit in the prompt with choices open sets no priority", page = three |> openOn "al-2", form = startWritten, typedIn = inPrompt, key = "1", onBody = [ Main.PriorityChosen (inAlpha "al-2") 1 ], inTheForm = [] }
                , { name = "j in the prompt with choices open does not close them", page = three |> openOn "al-2", form = startWritten, typedIn = inPrompt, key = "j", onBody = [ Main.ChoicesClosed ], inTheForm = [] }
                , { name = "Esc in the prompt with choices open is Esc", page = three |> openOn "al-2", form = startWritten, typedIn = inPrompt, key = "Escape", onBody = [ Main.ChoicesClosed ], inTheForm = [ Main.EscapePressed ] }
                , { name = "? in the prompt with choices open is only typed", page = three |> openOn "al-2", form = startWritten, typedIn = inPrompt, key = "?", onBody = [ Main.ChoicesClosed ], inTheForm = [] }
                , { name = "~ in the prompt with choices open is only typed", page = three |> openOn "al-2", form = startWritten, typedIn = inPrompt, key = "~", onBody = [ Main.ChoicesClosed ], inTheForm = [] }
                ]
            )
        , describe "with a bead's choices open and the focus in the start form, Esc closes the choices first and hides the form on the next press"
            (List.map
                (\attempt ->
                    test attempt.name <|
                        \_ ->
                            let
                                opened : Main.Model
                                opened =
                                    three |> apply attempt.before |> openOn "al-2" |> apply attempt.after

                                escape : Main.Model -> Main.Model
                                escape =
                                    keyed (attempt.typedIn "Escape")
                            in
                            opened
                                |> Expect.all
                                    [ escape >> openChoices 0
                                    , escape >> viewing >> Query.has [ Test.Html.Selector.id "start-box" ]
                                    , escape >> escape >> viewing >> Query.hasNot [ Test.Html.Selector.id "start-box" ]
                                    ]
                )
                [ { name = "a waiting form, opened again over the choices", before = startSubmitted ++ [ Main.StartClosed ], after = [ Main.StartOpened ], typedIn = onStartForm }
                , { name = "a form being written", before = startWritten, after = [], typedIn = inPrompt }
                ]
            )
        , test "once the form of a waiting start is closed, j, k, p and a digit move the focus and set a priority" <|
            \_ ->
                three
                    |> apply (startSubmitted ++ [ Main.StartClosed ])
                    |> keys [ "j", "j", "k", "j", "p", "4" ]
                    |> Expect.all
                        [ focusedIs "al-2" 3
                        , rowShows "al-2" "P4" True
                        ]
        ]


confirming : Test
confirming =
    describe "a change on its way"
        [ test "shows the new priority while the bead stays where it is, also over a read made meanwhile" <|
            \_ ->
                let
                    ( chosen, _ ) =
                        choose "al-3" "0" three
                in
                chosen
                    |> Expect.all
                        [ rowShows "al-3" "P0" True
                        , listed [ "al-1", "al-2", "al-3" ]
                        , apply [ read 1 [ ( "alpha", threeBeads ) ] ] >> rowShows "al-3" "P0" True
                        ]
        , describe "once confirmed, the bead takes its place by priority then id and keeps the focus"
            (List.map
                (\move ->
                    test move.name <|
                        \_ ->
                            let
                                ( chosen, change ) =
                                    page [ ( "alpha", move.beads ) ] |> focus move.bead |> choose move.bead move.digit
                            in
                            chosen
                                |> apply [ landed change 5 ]
                                |> Expect.all
                                    [ listed move.want
                                    , rowShows move.bead move.shows False
                                    , focusedIs move.bead 3
                                    ]
                )
                [ { name = "between two of its new priority, by id"
                  , beads = [ bead "al-2" 1, bead "al-1" 3, bead "al-3" 3 ]
                  , bead = "al-2"
                  , digit = "3"
                  , shows = "P3"
                  , want = [ "al-1", "al-2", "al-3" ]
                  }
                , { name = "to the top of those that are not ready, the ready one staying first"
                  , beads = [ bead "al-2" 1, ready (bead "al-1" 3), bead "al-3" 3 ]
                  , bead = "al-3"
                  , digit = "0"
                  , shows = "P0"
                  , want = [ "al-1", "al-3", "al-2" ]
                  }
                ]
            )
        , describe "a confirmed change is laid over a read older than it, and no other"
            (List.map
                (\reading ->
                    test reading.name <|
                        \_ ->
                            let
                                ( chosen, change ) =
                                    choose "al-3" "0" three
                            in
                            chosen
                                |> apply [ landed change 5, read reading.seq [ ( "alpha", threeBeads ) ] ]
                                |> Expect.all
                                    [ listed reading.want
                                    , rowShows "al-3" reading.shows False
                                    ]
                )
                [ { name = "a read just before the change keeps it", seq = 4, want = [ "al-3", "al-1", "al-2" ], shows = "P0" }
                , { name = "a read at the change is shown as given", seq = 5, want = [ "al-1", "al-2", "al-3" ], shows = "P3" }
                , { name = "a later read is shown as given", seq = 6, want = [ "al-1", "al-2", "al-3" ], shows = "P3" }
                ]
            )
        , test "a reply that comes after a read holding the change leaves that read as given" <|
            \_ ->
                let
                    ( chosen, change ) =
                        choose "al-3" "0" three
                in
                chosen
                    |> apply [ read 5 [ ( "alpha", threeBeads ) ], landed change 5 ]
                    |> rowShows "al-3" "P3" False
        , test "two quick changes are sent one at a time in the order made, ending at the second" <|
            \_ ->
                let
                    ( first, one ) =
                        choose "al-3" "0" three

                    second : Main.Model
                    second =
                        first |> openOn "al-3"

                    confirmed : Main.Model
                    confirmed =
                        second |> press (choice "3") |> apply [ landed one 5 ]

                    next : List Api.Request
                    next =
                        changesSent (second |> press (choice "3")) (landed one 5)
                in
                second
                    |> Expect.all
                        [ requestsOfPress (choice "3") >> Expect.equal []
                        , press (choice "3") >> rowShows "al-3" "P3" True
                        , \_ -> next |> expectPriority "al-3" 3
                        , \_ -> List.map changeId next |> Expect.notEqual [ one ]
                        , \_ -> confirmed |> rowShows "al-3" "P3" True
                        , \_ -> confirmed |> listed [ "al-3", "al-1", "al-2" ]
                        , \_ ->
                            confirmed
                                |> apply (List.map (\request -> landed (changeId request) 6) next)
                                |> Expect.all
                                    [ rowShows "al-3" "P3" False
                                    , listed [ "al-1", "al-2", "al-3" ]
                                    ]
                        ]
        ]


refusing : Test
refusing =
    describe "a refused change"
        [ test "shows docket's reason on the bead, which has its priority back" <|
            \_ ->
                refusedOnThird
                    |> Expect.all
                        [ viewing >> row "al-3" >> Query.find [ part "refused" ] >> Query.has [ exactText "Not applied: bd could not set al-3's priority: database is locked" ]
                        , rowShows "al-3" "P3" False
                        , viewing >> Query.findAll [ part "refused" ] >> Query.count (Expect.equal 1)
                        ]
        , describe "the reason stays until the owner next sets that bead's priority"
            (List.map
                (\next ->
                    test next.name <|
                        \_ ->
                            choose next.bead "1" refusedOnThird
                                |> Tuple.first
                                |> viewing
                                |> Query.findAll [ part "refused" ]
                                |> Query.count (Expect.equal next.reasons)
                )
                [ { name = "setting that bead again removes it", bead = "al-3", reasons = 0 }
                , { name = "setting another bead keeps it", bead = "al-2", reasons = 1 }
                ]
            )
        , test "the changes queued behind it are still sent, one after another" <|
            \_ ->
                let
                    ( first, one ) =
                        choose "al-3" "0" three

                    ( second, _ ) =
                        choose "al-2" "1" first

                    ( third, _ ) =
                        choose "al-1" "2" second

                    refused : Main.Msg
                    refused =
                        replied one (status 400 "database is locked")

                    next : List Api.Request
                    next =
                        changesSent third refused

                    landedNext : Main.Msg
                    landedNext =
                        landed (List.map changeId next |> String.concat) 5
                in
                third
                    |> Expect.all
                        [ \_ -> next |> expectPriority "al-2" 1
                        , \m -> changesSent (m |> apply [ refused ]) landedNext |> expectPriority "al-1" 2
                        ]
        ]


retrying : Test
retrying =
    describe "a change that did not get through"
        [ test "is sent again after 1 s with the same id, then after 2 s, ahead of the one made later" <|
            \_ ->
                let
                    ( first, one ) =
                        choose "al-3" "0" three

                    ( second, _ ) =
                        choose "al-2" "1" first

                    once : Main.Model
                    once =
                        second |> apply [ replied one (status 503 "docket does not know the beads of al yet") ]

                    again : Main.Model
                    again =
                        once |> apply [ Main.RetryTicked, Main.ChangeReplied one Sync.Failed ]

                    resent : Api.Request
                    resent =
                        priorityRequest "al-3" 0 one
                in
                once
                    |> Expect.all
                        [ rowShows "al-3" "P0" True
                        , viewing >> Query.findAll [ part "refused" ] >> Query.count (Expect.equal 0)
                        , \m -> changesSent m Main.RetryTicked |> Expect.equal [ resent ]
                        , \_ -> changesSent again Main.RetryTicked |> Expect.equal []
                        , \_ -> changesSent (again |> apply [ Main.RetryTicked ]) Main.RetryTicked |> Expect.equal [ resent ]
                        ]
        ]


syncing : Test
syncing =
    describe "the line on unsent changes"
        (List.map
            (\state ->
                test state.name <|
                    \_ ->
                        state.page |> syncLine state.line
            )
            [ { name = "counts a priority change being sent"
              , page = threaded |> choose "al-3" "0" |> Tuple.first
              , line = Just "Sending 1 change…"
              }
            , { name = "counts both queues' changes"
              , page = threaded |> pickThread "c1" |> Tuple.first |> choose "al-3" "0" |> Tuple.first
              , line = Just "Sending 2 changes…"
              }
            , { name = "says a priority change waits"
              , page = threaded |> choose "al-3" "0" |> failing 1
              , line = Just "No connection: 1 change waits to send. Retrying in 1 s. "
              }
            , { name = "reads as waiting when only the priority change waits"
              , page = threaded |> pickThread "c1" |> Tuple.first |> choose "al-3" "0" |> failing 1
              , line = Just "No connection: 2 changes wait to send. Retrying in 1 s. "
              }
            , { name = "reads as waiting when only the thread's change waits"
              , page = threaded |> pickThread "c1" |> failing 3 |> choose "al-3" "0" |> Tuple.first
              , line = Just "No connection: 2 changes wait to send. Retrying in 4 s. "
              }
            , { name = "gives the shorter wait when it is the priority queue's"
              , page = threaded |> pickThread "c1" |> failing 3 |> choose "al-3" "0" |> failing 1
              , line = Just "No connection: 2 changes wait to send. Retrying in 1 s. "
              }
            , { name = "gives the shorter wait when it is the threads' queue's"
              , page = threaded |> choose "al-3" "0" |> failing 3 |> pickThread "c1" |> failing 1
              , line = Just "No connection: 2 changes wait to send. Retrying in 1 s. "
              }
            , { name = "starts again at 1 s for the change after one that failed twice and landed"
              , page = landedAfterTwoFailures |> choose "al-2" "0" |> failing 1
              , line = Just "No connection: 1 change waits to send. Retrying in 1 s. "
              }
            , { name = "is gone once the change is confirmed"
              , page = threaded |> choose "al-3" "0" |> (\( m, change ) -> apply [ landed change 5 ] m)
              , line = Nothing
              }
            ]
            ++ [ test "offers Reload when only a priority change waits" <|
                    \_ ->
                        threaded
                            |> choose "al-3" "0"
                            |> failing 1
                            |> viewing
                            |> Query.find [ attribute (Html.Attributes.attribute "data-piece" "sync") ]
                            |> Query.has [ tag "button", containing [ exactText "Reload" ] ]
               ]
        )


apart : Test
apart =
    describe "the two queues"
        [ test "a thread's change is sent at once while a priority change waits" <|
            \_ ->
                let
                    waiting : Main.Model
                    waiting =
                        threaded |> choose "al-3" "0" |> failing 1
                in
                changesSent waiting (Main.AnswerPressed "c1" "8080")
                    |> List.map .url
                    |> Expect.equal [ "/api/cards/c1/answer" ]
        , test "a priority change is sent at once while a thread's change waits" <|
            \_ ->
                threaded
                    |> pickThread "c1"
                    |> failing 1
                    |> openOn "al-3"
                    |> requestsOfPress (choice "0")
                    |> expectPriority "al-3" 0
        , test "the two queues' changes have ids of their own" <|
            \_ ->
                let
                    ( picked, thread ) =
                        pickThread "c1" threaded

                    ( first, one ) =
                        choose "al-3" "0" picked

                    two : List String
                    two =
                        first
                            |> apply [ landed one 5 ]
                            |> openOn "al-2"
                            |> requestsOfPress (choice "0")
                            |> List.map changeId
                in
                (thread :: one :: two)
                    |> Set.fromList
                    |> Set.size
                    |> Expect.equal 3
        , describe "u takes back the thread's change and leaves the priority as set"
            (List.map
                (\state ->
                    test state.name <|
                        \_ ->
                            state.page
                                |> apply [ Main.UndoKeyed ]
                                |> Expect.all
                                    [ syncLine state.line
                                    , rowShows "al-3" "P0" state.unsent
                                    ]
                )
                [ { name = "while the priority change waits"
                  , page = threaded |> pickThread "c1" |> failing 1 |> choose "al-3" "0" |> failing 1
                  , line = Just "No connection: 1 change waits to send. Retrying in 1 s. "
                  , unsent = True
                  }
                , { name = "after the priority change was confirmed"
                  , page = threaded |> pickThread "c1" |> failing 1 |> choose "al-3" "0" |> (\( m, change ) -> apply [ landed change 5 ] m)
                  , line = Nothing
                  , unsent = False
                  }
                ]
            )
        , test "u with only a priority change waiting sends nothing and keeps it" <|
            \_ ->
                let
                    waiting : Main.Model
                    waiting =
                        threaded |> choose "al-3" "0" |> failing 1
                in
                waiting
                    |> Expect.all
                        [ \m -> changesSent m Main.UndoKeyed |> Expect.equal []
                        , apply [ Main.UndoKeyed ] >> rowShows "al-3" "P0" True
                        ]
        ]


keeping : Test
keeping =
    describe "the priority changes in a report"
        [ describe "every message of a change reads back from its own encoding"
            (List.map
                (\sent ->
                    test sent.name <|
                        \_ -> roundTrips sent.msg
                )
                [ { name = "a press on a row", msg = pressed (row "al-2") three }
                , { name = "a press on the priority button", msg = pressed (priorityButton (row "al-2")) three }
                , { name = "a press on a choice", msg = pressed (choice "0") (openOn "al-2" three) }
                , { name = "j", msg = List.head (heard (keydown "j" "BODY" False) three) }
                , { name = "p", msg = List.head (heard (keydown "p" "BODY" False) (focus "al-2" three)) }
                , { name = "a digit", msg = List.head (heard (keydown "0" "BODY" False) (openOn "al-2" three)) }
                , { name = "a key that closes the choices", msg = List.head (heard (keydown "x" "BODY" False) (openOn "al-2" three)) }
                , { name = "a read, with its Docket-Seq", msg = Just (read 7 [ ( "alpha", threeBeads ) ]) }
                ]
            )
        , test "a page restored from a report's messages shows the focus, the choices, the refusal and the confirmed change" <|
            \_ ->
                restoring { messages = Main.messages busy, scroll = { x = 0, y = 0 }, model = Nothing }
                    |> showsBusy
        , test "a page restored from a report's saved page shows the same" <|
            \_ ->
                restoring (saving busy)
                    |> showsBusy
        , test "a page restored from a saved page with a bead focused and no choices open has just that" <|
            \_ ->
                restoring (saving (three |> focus "al-2"))
                    |> Expect.all
                        [ focusedIs "al-2" 3
                        , openChoices 0
                        ]
        , test "a replayed report keeps a later read's priority over the change confirmed before it" <|
            \_ ->
                let
                    ( chosen, change ) =
                        choose "al-3" "0" three

                    later : Main.Model
                    later =
                        chosen |> apply [ landed change 5, read 6 [ ( "alpha", threeBeads ) ] ]
                in
                restoring { messages = Main.messages later, scroll = { x = 0, y = 0 }, model = Nothing }
                    |> rowShows "al-3" "P3" False
        , test "a restored page keeps a confirmed change over an older read" <|
            \_ ->
                let
                    ( chosen, change ) =
                        choose "al-3" "0" three
                in
                restoring (saving (chosen |> apply [ landed change 5 ]))
                    |> apply [ read 4 [ ( "alpha", threeBeads ) ] ]
                    |> rowShows "al-3" "P0" False
        , test "a restored page never sends the change it was saved with" <|
            \_ ->
                restoredWaiting
                    |> Expect.all
                        [ rowShows "al-3" "P0" True
                        , \m ->
                            List.repeat 12 Main.RetryTicked
                                |> List.foldl (\tick ( page_, sent ) -> ( apply [ tick ] page_, sent ++ changesSent page_ tick )) ( m, [] )
                                |> Tuple.second
                                |> Expect.equal []
                        ]
        , test "the owner's change on a restored page drops the saved one and sends only the new" <|
            \_ ->
                let
                    opened : Main.Model
                    opened =
                        restoredWaiting |> openOn "al-2"
                in
                opened
                    |> Expect.all
                        [ requestsOfPress (choice "0") >> List.map .url >> Expect.equal [ "/api/beads/al-2/priority?project=%2Fw%2Falpha" ]
                        , press (choice "0") >> rowShows "al-3" "P3" False
                        ]
        ]



-- PAGES


{-| The start form opened and filled in, not yet submitted.
-}
startWritten : List Main.Msg
startWritten =
    [ Main.StartOpened
    , Main.ProjectsLoaded (Ok [ "docket" ])
    , Main.StartProjectPicked "docket"
    , Main.StartModePicked "auto"
    , Main.StartPromptTyped "fix it"
    ]


{-| The start form opened, filled in and submitted, its start not yet confirmed.
-}
startSubmitted : List Main.Msg
startSubmitted =
    startWritten ++ [ Main.StartSubmitted ]


inAlpha : String -> { project : String, id : String }
inAlpha beadId =
    { project = "/w/alpha", id = beadId }


{-| A keydown on the start form itself, which has the focus while its start
waits.
-}
onStartForm : String -> Encode.Value
onStartForm pressedKey =
    Encode.object
        [ ( "key", Encode.string pressedKey )
        , ( "repeat", Encode.bool False )
        , ( "target", Encode.object [ ( "tagName", Encode.string "DIV" ), ( "id", Encode.string "start-box" ), ( "isContentEditable", Encode.bool False ) ] )
        ]


{-| A keydown in the prompt of a start form being written.
-}
inPrompt : String -> Encode.Value
inPrompt pressedKey =
    Encode.object
        [ ( "key", Encode.string pressedKey )
        , ( "repeat", Encode.bool False )
        , ( "target", Encode.object [ ( "tagName", Encode.string "TEXTAREA" ), ( "id", Encode.string "start-prompt" ), ( "isContentEditable", Encode.bool False ) ] )
        ]


type alias Listed =
    { id : String
    , priority : Int
    , kind : String
    , parent : Maybe String
    , ready : Bool
    }


bead : String -> Int -> Listed
bead beadId priority =
    { id = beadId, priority = priority, kind = "task", parent = Nothing, ready = False }


epic : String -> Int -> Listed
epic beadId priority =
    let
        base : Listed
        base =
            bead beadId priority
    in
    { base | kind = "epic" }


ready : Listed -> Listed
ready listed_ =
    { listed_ | ready = True }


{-| The backlog page after a read at seq 1 of these projects.
-}
page : List ( String, List Listed ) -> Main.Model
page projects =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "backlog", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first
        |> apply [ read 1 projects ]


threeBeads : List Listed
threeBeads =
    [ bead "al-1" 1, bead "al-2" 2, bead "al-3" 3 ]


three : Main.Model
three =
    page [ ( "alpha", threeBeads ) ]


{-| The three beads, on a page whose board has two open threads.
-}
threaded : Main.Model
threaded =
    let
        card : Board.Card
        card =
            Fixtures.card

        board : Board.Board
        board =
            { seq = 1
            , home = ""
            , running = []
            , prefixes = []
            , units = []
            , notifications = Nothing
            , reports = []
            , schedulerOn = False
            , schedulerRuns = []
            , feed = []
            , undo = Nothing
            , sessions = [ Fixtures.session [ { card | id = "c1" }, { card | id = "c2" } ] ]
            }
    in
    three |> apply [ Main.BoardLoaded Nothing (Ok board) ]


{-| al-3's change to 0 failed twice, was sent again and was confirmed.
-}
landedAfterTwoFailures : Main.Model
landedAfterTwoFailures =
    let
        ( chosen, change ) =
            choose "al-3" "0" threaded
    in
    failing 2 ( chosen, change )
        |> untilSent change 20
        |> apply [ landed change 5 ]


grouped : Main.Model
grouped =
    let
        child : Listed
        child =
            bead "al-e.1" 2
    in
    page
        [ ( "alpha", [ bead "al-9" 1, epic "al-e" 2, { child | parent = Just "al-e" } ] )
        , ( "beta", [ bead "be-1" 0 ] )
        ]


twins : Main.Model
twins =
    page [ ( "alpha", [ bead "al-1" 2 ] ), ( "beta", [ bead "al-1" 2 ] ) ]


refusedOnThird : Main.Model
refusedOnThird =
    let
        ( chosen, change ) =
            choose "al-3" "0" three
    in
    chosen |> apply [ replied change (status 400 "bd could not set al-3's priority: database is locked") ]


{-| al-3's change to 0 confirmed, al-2's refused, al-1 focused with its choices
open.
-}
busy : Main.Model
busy =
    let
        ( first, one ) =
            choose "al-3" "0" three

        ( second, two ) =
            first |> apply [ landed one 5 ] |> choose "al-2" "4"
    in
    second
        |> apply [ replied two (status 400 "database is locked") ]
        |> focus "al-1"
        |> key "p"


showsBusy : Main.Model -> Expect.Expectation
showsBusy =
    Expect.all
        [ listed [ "al-3", "al-1", "al-2" ]
        , rowShows "al-3" "P0" False
        , rowShows "al-2" "P2" False
        , viewing >> row "al-2" >> Query.has [ exactText "Not applied: database is locked" ]
        , focusedIs "al-1" 3
        , choicesIn (row "al-1") "1"
        ]


restoredWaiting : Main.Model
restoredWaiting =
    restoring (saving (three |> choose "al-3" "0" |> failing 1))


saving : Main.Model -> Main.Report
saving filed =
    { messages = []
    , scroll = { x = 0, y = 0 }
    , model = Decode.decodeValue Main.modelDecoder (Main.encodeModel filed) |> Result.toMaybe
    }


restoring : Main.Report -> Main.Model
restoring report =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "backlog", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first
        |> apply [ Main.ReportLoaded (Ok report) ]



-- MESSAGES


{-| A read of the backlog answered with this Docket-Seq, each project under /w.
-}
read : Int -> List ( String, List Listed ) -> Main.Msg
read seq projects =
    let
        encodeBead : Listed -> Encode.Value
        encodeBead listed_ =
            Encode.object
                (( "id", Encode.string listed_.id )
                    :: ( "title", Encode.string "Fix the login" )
                    :: ( "status", Encode.string "open" )
                    :: ( "priority", Encode.int listed_.priority )
                    :: ( "type", Encode.string listed_.kind )
                    :: ( "labels", Encode.list Encode.string [] )
                    :: ( "ready", Encode.bool listed_.ready )
                    :: (Maybe.map (\parent -> [ ( "parent", Encode.string parent ) ]) listed_.parent |> Maybe.withDefault [])
                )

        encodeProject : ( String, List Listed ) -> Encode.Value
        encodeProject ( name, beads ) =
            Encode.object
                [ ( "project", Encode.string ("/w/" ++ name) )
                , ( "name", Encode.string name )
                , ( "beads", Encode.list encodeBead beads )
                ]
    in
    Main.BacklogLoaded
        (Api.backlogResult
            (Http.GoodStatus_ (metadata 200 seq) (Encode.encode 0 (Encode.object [ ( "projects", Encode.list encodeProject projects ) ])))
        )


metadata : Int -> Int -> Http.Metadata
metadata code seq =
    { url = "", statusCode = code, statusText = "", headers = Dict.fromList [ ( "docket-seq", String.fromInt seq ) ] }


landed : String -> Int -> Main.Msg
landed change seq =
    Main.ChangeReplied change (Api.changeResult (Http.GoodStatus_ (metadata 200 seq) "{}"))


replied : String -> Http.Response String -> Main.Msg
replied change response =
    Main.ChangeReplied change (Api.changeResult response)


status : Int -> String -> Http.Response String
status code why =
    Http.BadStatus_ (metadata code 0) (Encode.encode 0 (Encode.object [ ( "error", Encode.string why ) ]))


priorityRequest : String -> Int -> String -> Api.Request
priorityRequest beadId priority change =
    { method = "POST"
    , url = "/api/beads/" ++ beadId ++ "/priority?project=%2Fw%2Falpha"
    , headers = [ ( "Docket-Page", "page-1" ), ( "Docket-Change", change ) ]
    , body = Just (Encode.object [ ( "priority", Encode.int priority ) ])
    , timeout = Just 10000
    }


{-| One request, setting this priority of alpha's bead under a change id.
-}
expectPriority : String -> Int -> List Api.Request -> Expect.Expectation
expectPriority beadId priority sent =
    case sent of
        [ request ] ->
            request |> Expect.equal (priorityRequest beadId priority (changeId request))

        _ ->
            sent |> List.map .url |> Expect.equal [ "one priority request for " ++ beadId ]


changeId : Api.Request -> String
changeId request =
    Dict.get "Docket-Change" (Dict.fromList request.headers) |> Maybe.withDefault ""


{-| The changes a message sends, leaving out any read it sets off.
-}
changesSent : Main.Model -> Main.Msg -> List Api.Request
changesSent model msg =
    Main.requestsFor model msg |> List.filter (\request -> changeId request /= "")



-- THE OWNER


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


keydown : String -> String -> Bool -> Encode.Value
keydown =
    chord []


{-| A keydown on an input of this type.
-}
onInput : String -> String -> Encode.Value
onInput inputType pressedKey =
    Encode.object
        [ ( "key", Encode.string pressedKey )
        , ( "ctrlKey", Encode.bool False )
        , ( "altKey", Encode.bool False )
        , ( "metaKey", Encode.bool False )
        , ( "shiftKey", Encode.bool False )
        , ( "repeat", Encode.bool False )
        , ( "target"
          , Encode.object
                [ ( "tagName", Encode.string "INPUT" )
                , ( "type", Encode.string inputType )
                , ( "isContentEditable", Encode.bool False )
                ]
          )
        ]


{-| A keydown with these modifier flags set.
-}
chord : List String -> String -> String -> Bool -> Encode.Value
chord heldFlags pressedKey tagName repeat =
    let
        flag : String -> ( String, Encode.Value )
        flag name =
            ( name, Encode.bool (List.member name heldFlags) )
    in
    Encode.object
        [ ( "key", Encode.string pressedKey )
        , flag "ctrlKey"
        , flag "altKey"
        , flag "metaKey"
        , flag "shiftKey"
        , ( "repeat", Encode.bool repeat )
        , ( "target", Encode.object [ ( "tagName", Encode.string tagName ), ( "isContentEditable", Encode.bool False ) ] )
        ]


{-| The messages a keydown gives the page, from both of its key listeners.
-}
heard : Encode.Value -> Main.Model -> List Main.Msg
heard event model =
    List.filterMap (\decoder -> Decode.decodeValue (decoder model) event |> Result.toMaybe)
        [ Main.keyDecoder, Main.cardKeyDecoder ]


keyed : Encode.Value -> Main.Model -> Main.Model
keyed event model =
    apply (heard event model) model


plain : String -> Encode.Value
plain pressedKey =
    keydown pressedKey "BODY" False


{-| Shift's own keydown, which comes before any key typed with it.
-}
shiftDown : Encode.Value
shiftDown =
    chord [ "shiftKey" ] "Shift" "BODY" False


typed : List Encode.Value -> Main.Model -> Main.Model
typed events model =
    List.foldl keyed model events


key : String -> Main.Model -> Main.Model
key pressedKey =
    keyed (plain pressedKey)


keys : List String -> Main.Model -> Main.Model
keys pressedKeys model =
    List.foldl key model pressedKeys


sentBy : String -> Main.Model -> List Api.Request
sentBy pressedKey =
    sentThrough [ plain pressedKey ]


{-| The changes these keydowns send, one after the other.
-}
sentThrough : List Encode.Value -> Main.Model -> List Api.Request
sentThrough events model =
    List.foldl
        (\event ( page_, sent ) ->
            ( keyed event page_, sent ++ List.concatMap (changesSent page_) (heard event page_) )
        )
        ( model, [] )
        events
        |> Tuple.second


{-| The page after the key, and the id of the change it sent.
-}
sending : String -> Main.Model -> ( Main.Model, String )
sending pressedKey model =
    ( key pressedKey model, sentBy pressedKey model |> List.map changeId |> String.concat )


pressed : (Query.Single Main.Msg -> Query.Single Main.Msg) -> Main.Model -> Maybe Main.Msg
pressed target model =
    viewing model
        |> target
        |> Event.simulate Event.click
        |> Event.toResult
        |> Result.toMaybe


press : (Query.Single Main.Msg -> Query.Single Main.Msg) -> Main.Model -> Main.Model
press target model =
    apply (pressed target model |> Maybe.map List.singleton |> Maybe.withDefault []) model


requestsOfPress : (Query.Single Main.Msg -> Query.Single Main.Msg) -> Main.Model -> List Api.Request
requestsOfPress target model =
    pressed target model
        |> Maybe.map (changesSent model)
        |> Maybe.withDefault []


focus : String -> Main.Model -> Main.Model
focus beadId =
    press (row beadId)


openOn : String -> Main.Model -> Main.Model
openOn beadId =
    press (priorityButton (row beadId))


{-| Sets a bead's priority by tap; the page and the id of the change it sent,
"" when it sent none.
-}
choose : String -> String -> Main.Model -> ( Main.Model, String )
choose beadId digit model =
    let
        opened : Main.Model
        opened =
            openOn beadId model
    in
    ( press (choice digit) opened, requestsOfPress (choice digit) opened |> List.map changeId |> String.concat )


pickThread : String -> Main.Model -> ( Main.Model, String )
pickThread card model =
    let
        msg : Main.Msg
        msg =
            Main.AnswerPressed card "8080"
    in
    ( apply [ msg ] model, changesSent model msg |> List.map changeId |> String.concat )


{-| The page after the change's first n attempts failed.
-}
failing : Int -> ( Main.Model, String ) -> Main.Model
failing n ( model, change ) =
    let
        failed : Main.Model
        failed =
            apply [ Main.ChangeReplied change Sync.Failed ] model
    in
    if n <= 1 then
        failed

    else
        failing (n - 1) ( untilSent change 20 failed, change )


untilSent : String -> Int -> Main.Model -> Main.Model
untilSent change ticks model =
    let
        next : Main.Model
        next =
            apply [ Main.RetryTicked ] model
    in
    if ticks == 0 || List.member change (List.map changeId (changesSent model Main.RetryTicked)) then
        next

    else
        untilSent change (ticks - 1) next



-- THE PAGE AS DRAWN


viewing : Main.Model -> Query.Single Main.Msg
viewing model =
    Main.view model |> Query.fromHtml


{-| The page's encoded state, which holds no history.
-}
saved : Main.Model -> String
saved model =
    Encode.encode 0 (Main.encodeModel model)


row : String -> Query.Single msg -> Query.Single msg
row beadId =
    Query.find [ part "bead", containing [ exactText beadId ] ]


heading : String -> Query.Single msg -> Query.Single msg
heading beadId =
    Query.find [ part "heading", containing [ exactText beadId ] ]


inProject : String -> Query.Single msg -> Query.Single msg
inProject name =
    Query.find [ attribute (Html.Attributes.attribute "data-piece" "backlog-project"), containing [ part "name", containing [ exactText name ] ] ]


priorityButton : (Query.Single msg -> Query.Single msg) -> Query.Single msg -> Query.Single msg
priorityButton entry =
    entry >> Query.find [ tag "button", part "priority" ]


choice : String -> Query.Single msg -> Query.Single msg
choice digit =
    Query.find [ part "choices" ] >> Query.find [ tag "button", containing [ exactText digit ] ]


openChoices : Int -> Main.Model -> Expect.Expectation
openChoices count =
    viewing >> Query.findAll [ part "choices" ] >> Query.count (Expect.equal count)


{-| The entry holds the five choices in order, the current one only marked so.
-}
choicesIn : (Query.Single Main.Msg -> Query.Single Main.Msg) -> String -> Main.Model -> Expect.Expectation
choicesIn entry current =
    viewing
        >> entry
        >> Query.find [ part "choices" ]
        >> Expect.all
            [ Query.findAll [ tag "button", attribute (Html.Attributes.attribute "aria-current" "true") ] >> Query.count (Expect.equal 1)
            , Query.findAll [ tag "button" ]
                >> Expect.all
                    (Query.count (Expect.equal 5)
                        :: List.indexedMap
                            (\index digit -> Query.index index >> choiceReads digit (digit == current))
                            [ "0", "1", "2", "3", "4" ]
                    )
            ]


choiceReads : String -> Bool -> Query.Single msg -> Expect.Expectation
choiceReads digit current button =
    if current then
        Query.has [ exactText digit, attribute (Html.Attributes.attribute "aria-current" "true") ] button

    else
        Expect.all
            [ Query.has [ exactText digit ]
            , Query.hasNot [ attribute (Html.Attributes.attribute "aria-current" "true") ]
            ]
            button


priorityReads : String -> Bool -> Query.Single msg -> Expect.Expectation
priorityReads priority unsent entry =
    let
        marks : Int
        marks =
            if unsent then
                1

            else
                0
    in
    Expect.all
        [ Query.find [ tag "button", part "priority" ] >> Query.has [ exactText priority ]
        , Query.findAll [ part "unsent" ] >> Query.count (Expect.equal marks)
        , Query.findAll [ part "unsent", exactText "Not sent yet" ] >> Query.count (Expect.equal marks)
        ]
        entry


rowShows : String -> String -> Bool -> Main.Model -> Expect.Expectation
rowShows beadId priority unsent =
    viewing >> row beadId >> priorityReads priority unsent


{-| The beads drawn, top to bottom.
-}
listed : List String -> Main.Model -> Expect.Expectation
listed ids =
    viewing >> Query.findAll [ part "bead" ] >> reads ids


headings : List String -> Main.Model -> Expect.Expectation
headings ids =
    viewing >> Query.findAll [ part "heading" ] >> reads ids


reads : List String -> Query.Multiple msg -> Expect.Expectation
reads ids =
    Expect.all
        (Query.count (Expect.equal (List.length ids))
            :: List.indexedMap (\index beadId -> Query.index index >> Query.has [ exactText beadId ]) ids
        )


{-| This bead or heading alone is focused, of the given number drawn.
-}
focusedIs : String -> Int -> Main.Model -> Expect.Expectation
focusedIs beadId drawn =
    viewing
        >> Expect.all
            [ Query.findAll [ place "focused" ] >> reads [ beadId ]
            , Query.findAll [ place "none" ] >> Query.count (Expect.equal (drawn - 1))
            ]


syncLine : Maybe String -> Main.Model -> Expect.Expectation
syncLine want =
    let
        line : Selector
        line =
            attribute (Html.Attributes.attribute "data-piece" "sync")
    in
    case want of
        Just sentence ->
            viewing >> Query.find [ line ] >> Query.has [ exactText sentence ]

        Nothing ->
            viewing >> Query.findAll [ line ] >> Query.count (Expect.equal 0)


roundTrips : Maybe Main.Msg -> Expect.Expectation
roundTrips sent =
    case sent of
        Just msg ->
            Decode.decodeValue Main.msgDecoder (Main.encodeMsg msg)
                |> Expect.equal (Ok msg)

        Nothing ->
            Expect.fail "the page sent no message"


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)


place : String -> Selector
place name =
    attribute (Html.Attributes.attribute "data-place" name)
