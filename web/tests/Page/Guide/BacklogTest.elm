module Page.Guide.BacklogTest exposing (captions, suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (byCaption, disabledAttribute, linesRead, shown)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, tag)
import TestQuery exposing (dataPart, dataPiece, dataPlace, dataState)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "scheduler, not sent yet"
    , "scheduler refused"
    , "scheduler on, with the next bead"
    , "slots taken, with what keeps the free ones empty"
    , "slots taken, after a pass that stopped early"
    , "slots"
    , "slots, not sent yet"
    , "slots, not applied"
    , "find by label"
    , "nothing found"
    , "nothing selected"
    , "selected"
    , "holding list"
    , "holding list, more than one project, not all read"
    , "holding list, nothing held"
    , "holding list, unfolded"
    , "backlog project"
    , "backlog project, folded"
    , "backlog project, no beads"
    , "backlog project, failed"
    , "backlog project, ready not read"
    , "backlog project, cannot start"
    , "backlog project, searching"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the scheduler, not sent yet sample is the scheduler switch marked as not sent yet" <|
            \_ ->
                shown
                    |> byCaption "scheduler, not sent yet"
                    |> Query.find [ dataPiece "scheduler" ]
                    |> Expect.all
                        [ Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Not sent yet" ]
                        , Query.hasNot [ dataPart "refused" ]
                        , Query.findAll [ tag "button" ] >> Query.count (Expect.equal 1)
                        ]
        , test "the scheduler refused sample is the scheduler switch with why the press was not applied" <|
            \_ ->
                shown
                    |> byCaption "scheduler refused"
                    |> Query.find [ dataPiece "scheduler" ]
                    |> Expect.all
                        [ Query.find [ dataPart "refused" ] >> Query.has [ exactText "Not applied: docket is stopping" ]
                        , Query.hasNot [ dataPart "unsent" ]
                        , Query.findAll [ tag "button" ] >> Query.count (Expect.equal 1)
                        ]
        , test "the scheduler on, with the next bead sample names that bead" <|
            \_ ->
                shown
                    |> byCaption "scheduler on, with the next bead"
                    |> Query.find [ dataPart "next" ]
                    |> Query.has [ exactText "Next: sh-14 Icons" ]
        , describe "the slots taken samples say under the switch what keeps the free slots empty"
            (List.map
                (\( name, line ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption name
                                |> Query.find [ dataPart "slots-line" ]
                                |> Query.has [ exactText line ]
                )
                [ ( "slots taken, with what keeps the free ones empty", "5 of 8 slots taken. Of the beads marked ready, 14 wait for another bead, 2 were started before and 1 is being worked on. 1 more is ready and starts when docket looks next. al-g could not be started: no space left. The beads of shop could not be read." )
                , ( "slots taken, after a pass that stopped early", "5 of 8 slots taken. Docket could not look for work: rex could not list the windows of session docket: no server running" )
                ]
            )
        , describe "the slots samples are the slots field with a number, sent or not"
            (List.map
                (\( name, marks ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption name
                                |> Query.find [ dataPart "slots" ]
                                |> Expect.all
                                    [ Query.find [ tag "input" ] >> Query.has [ attribute (Html.Attributes.value "3") ]
                                    , Query.findAll [ dataPart "unsent", exactText "Not sent yet" ] >> Query.count (Expect.equal marks)
                                    ]
                )
                [ ( "slots", 0 )
                , ( "slots, not sent yet", 1 )
                ]
            )
        , test "the slots, not applied sample is the slots field with a number that was refused and why" <|
            \_ ->
                shown
                    |> byCaption "slots, not applied"
                    |> Query.find [ dataPart "slots" ]
                    |> Expect.all
                        [ Query.find [ dataPart "refused" ] >> Query.has [ exactText "Not applied: a whole number from 0 to 16. 3 holds." ]
                        , Query.find [ tag "input" ]
                            >> Expect.all
                                [ Query.has [ attribute (Html.Attributes.attribute "aria-invalid" "true") ]

                                -- the refused number, not the one that holds
                                , Query.hasNot [ attribute (Html.Attributes.value "3") ]
                                ]
                        , Query.hasNot [ exactText "0 to 16" ]
                        , Query.hasNot [ dataPart "unsent" ]
                        ]
        , test "the find by label sample is the find field with a word in it" <|
            \_ ->
                shown
                    |> byCaption "find by label"
                    |> Query.find [ dataPart "find" ]
                    |> Query.has [ tag "input", attribute (Html.Attributes.value "cart") ]
        , test "the nothing found sample says no bead has labels matching the word" <|
            \_ ->
                shown
                    |> byCaption "nothing found"
                    |> Query.has [ tag "p", exactText "No bead has labels matching “cart”" ]
        , test "the nothing selected sample is the start button, disabled" <|
            \_ ->
                shown
                    |> byCaption "nothing selected"
                    |> Query.find [ tag "button" ]
                    |> Query.has [ exactText "Start work on selected", disabledAttribute ]
        , test "the selected sample is the start button for two beads, in the flow" <|
            \_ ->
                shown
                    |> byCaption "selected"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ class "selection-bar" ]
                    |> Query.find [ tag "button" ]
                    |> Expect.all
                        [ Query.has [ exactText "Start work on selected (2)" ]
                        , Query.hasNot [ disabledAttribute ]
                        ]
        , test "the backlog project sample has Awaiting use, No epic and three epics, one epic's bead with a bead under it" <|
            \_ ->
                shown
                    |> byCaption "backlog project"
                    |> Query.find [ dataPiece "backlog-project" ]
                    |> Expect.all
                        [ Query.has [ dataState "listed" ]
                        , Query.find [ dataPart "name" ] >> Query.has [ exactText "shop" ]
                        , Query.find [ dataPart "header" ] >> Query.has [ expanded "true" ]
                        , Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPart "priority" ] >> Query.count (Expect.atLeast 1)
                        , Query.find [ dataPart "choices" ] >> Query.findAll [ tag "button" ] >> Query.count (Expect.atLeast 1)
                        , Query.findAll [ dataPart "group" ] >> Query.count (Expect.equal 5)
                        , Query.findAll [ dataPart "group" ] >> Query.index 0 >> Query.find [ dataPart "heading" ] >> Query.has [ exactText "Awaiting use (2)" ]
                        , Query.findAll [ dataPart "heading" ] >> Query.count (Expect.equal 5)
                        , Query.findAll [ dataBelow ] >> Query.count (Expect.equal 4)

                        -- The first list below is the epic's own, as the epic with beads
                        -- stands before the one without.
                        , Query.findAll [ dataBelow ]
                            >> Query.index 0
                            >> Expect.all
                                [ Query.children [ containing [ dataPart "bead" ] ] >> Query.count (Expect.atLeast 2)
                                , Query.children [ containing [ dataBelow ] ] >> Query.count (Expect.equal 1)
                                ]
                        , Query.findAll [ tag "p", dataBelow ] >> linesRead [ "No unclosed beads", "1 awaiting use" ]
                        , Query.find [ dataPart "group", containing [ exactText "No epic" ] ]
                            >> Query.findAll [ dataPart "bead" ]
                            >> Query.count (Expect.atLeast 1)
                        ]
        , describe "the backlog project sample holds one bead"
            (List.map
                (\( name, selectors ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption "backlog project"
                                |> Query.findAll selectors
                                |> Query.count (Expect.equal 1)
                )
                [ ( "ticked", [ tag "input", attribute (Html.Attributes.checked True) ] )
                , ( "whose checkbox says docket can't send its id, disabled", [ tag "input", disabledAttribute, attribute (Html.Attributes.title "docket can't send this id to a session") ] )
                , ( "in progress that names its session", [ dataPart "bead", containing [ dataPart "status", containing [ exactText "in_progress" ] ], containing [ dataPart "session", containing [ exactText "Shop dispatch" ] ] ] )
                , ( "tagged triage, needs-definition and awaiting-use", [ dataPart "bead", containing [ exactText "triage" ], containing [ exactText "needs-definition" ], containing [ exactText "awaiting-use" ] ] )
                , ( "of a type with no emoji", [ dataPart "type", class "tag" ] )
                , ( "focused", [ dataPlace "focused" ] )
                , ( "with its priority choices open", [ dataPart "choices" ] )
                ]
            )
        , test "the backlog project sample has one ready bead, and two disabled checkboxes, one of them for no reason it gives" <|
            \_ ->
                shown
                    |> byCaption "backlog project"
                    |> Expect.all
                        [ Query.findAll [ dataPart "ready" ] >> linesRead [ "ready" ]
                        , Query.findAll [ tag "input", disabledAttribute ] >> Query.count (Expect.equal 2)
                        ]
        , test "the backlog project sample has one priority not sent yet and one not applied" <|
            \_ ->
                shown
                    |> byCaption "backlog project"
                    |> Expect.all
                        [ Query.findAll [ dataPart "unsent" ] >> linesRead [ "Not sent yet" ]
                        , Query.findAll [ dataPart "refused" ] >> linesRead [ "Not applied: docket is stopping" ]
                        ]
        , test "the holding list sample is its heading over entries with their numbers behind" <|
            \_ ->
                shown
                    |> byCaption "holding list"
                    |> Query.find [ dataPiece "holding" ]
                    |> Expect.all
                        [ Query.has [ dataState "listed" ]
                        , Query.find [ tag "h2" ] >> Query.has [ exactText "Holding the backlog back" ]
                        , Query.findAll [ dataPart "unfold" ] >> linesRead [ "2 behind", "1 behind" ]
                        , Query.hasNot [ dataPart "project" ]
                        , Query.findAll [ dataPart "standing" ] >> linesRead [ "· stuck: blocked by hand", "· stuck: awaits your use" ]
                        , Query.findAll [ dataPart "entry" ] >> Query.count (Expect.equal 3)
                        ]
        , test "the holding list, more than one project sample names each entry's project and says why one was not read" <|
            \_ ->
                shown
                    |> byCaption "holding list, more than one project, not all read"
                    |> Query.find [ dataPiece "holding" ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "project" ] >> linesRead [ "· shop", "· docs" ]
                        , Query.findAll [ dataPart "failure" ] >> linesRead [ "tools: docket is stopping" ]
                        ]
        , test "the holding list, unfolded sample shows the chain behind its entry" <|
            \_ ->
                shown
                    |> byCaption "holding list, unfolded"
                    |> Expect.all
                        [ Query.find [ dataPart "unfold" ] >> Query.has [ expanded "true" ]
                        , Query.findAll [ dataPart "row" ] >> Query.count (Expect.equal 2)
                        ]
        , test "the holding list, nothing held sample is its one line" <|
            \_ ->
                shown
                    |> byCaption "holding list, nothing held"
                    |> Query.find [ dataPiece "holding" ]
                    |> Query.has [ dataState "empty" ]
        , test "the backlog project, folded sample is its name and count alone" <|
            \_ ->
                shown
                    |> byCaption "backlog project, folded"
                    |> Query.find [ dataPiece "backlog-project" ]
                    |> Expect.all
                        [ Query.children [] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPart "header" ] >> Query.has [ expanded "false" ]
                        , Query.find [ dataPart "name" ] >> Query.has [ exactText "shop" ]
                        , Query.find [ dataPart "count" ] >> Query.has [ exactText "3 beads, 1 ready" ]
                        ]
        , test "the backlog project, no beads sample says it has no unclosed beads" <|
            \_ ->
                shown
                    |> byCaption "backlog project, no beads"
                    |> Query.find [ dataPiece "backlog-project" ]
                    |> Expect.all
                        [ Query.has [ dataState "empty" ]
                        , Query.has [ tag "p", exactText "No unclosed beads" ]
                        , Query.hasNot [ dataPart "group" ]
                        ]
        , test "the backlog project, failed sample says why its beads could not be read, and shows none" <|
            \_ ->
                shown
                    |> byCaption "backlog project, failed"
                    |> Query.find [ dataPiece "backlog-project" ]
                    |> Expect.all
                        [ Query.has [ dataState "failed" ]
                        , Query.find [ dataPart "failure" ] >> Query.has [ exactText "docket is stopping" ]
                        , Query.hasNot [ dataPart "group" ]
                        , Query.hasNot [ dataPart "bead" ]
                        ]
        , test "the backlog project, ready not read sample says why over its beads" <|
            \_ ->
                shown
                    |> byCaption "backlog project, ready not read"
                    |> Query.find [ dataPiece "backlog-project" ]
                    |> Expect.all
                        [ Query.has [ dataState "listed" ]
                        , Query.children [] >> Query.index 1 >> Query.has [ dataPart "failure", exactText "docket is stopping" ]
                        , Query.findAll [ dataPart "bead" ] >> Query.count (Expect.atLeast 1)
                        ]
        , test "the backlog project, cannot start sample says where sessions can be started, its checkbox disabled" <|
            \_ ->
                shown
                    |> byCaption "backlog project, cannot start"
                    |> Expect.all
                        [ Query.find [ dataPart "cannot-start" ] >> Query.has [ exactText "docket can start sessions only in a directory in /work/" ]
                        , Query.find [ tag "input" ] >> Query.has [ disabledAttribute ]
                        ]
        , test "the backlog project, searching sample has a bead under an epic marked as listed for it" <|
            \_ ->
                shown
                    |> byCaption "backlog project, searching"
                    |> Expect.all
                        [ Query.findAll [ matchAbove ] >> Query.count (Expect.equal 1)
                        , Query.find [ matchAbove ] >> Query.has [ dataPart "heading" ]
                        , Query.find [ dataPart "group", containing [ matchAbove ] ]
                            >> Query.findAll [ dataPart "bead" ]
                            >> Query.count (Expect.atLeast 1)
                        ]
        ]


dataBelow : Test.Html.Selector.Selector
dataBelow =
    attribute (Html.Attributes.attribute "data-below" "")


matchAbove : Test.Html.Selector.Selector
matchAbove =
    attribute (Html.Attributes.attribute "data-match" "above")


expanded : String -> Test.Html.Selector.Selector
expanded value =
    attribute (Html.Attributes.attribute "aria-expanded" value)
