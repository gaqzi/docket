module Page.Guide.BacklogTest exposing (captions, suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (byCaption, disabledAttribute, linesRead, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, tag)
import TestQuery exposing (dataPart, dataPiece, dataPlace, dataState)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "scheduler, not sent yet"
    , "scheduler refused"
    , "find by label"
    , "nothing found"
    , "nothing selected"
    , "selected"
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
        [ test "the Backlog section holds its thirteen samples, and the Rendered text section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 32 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 13)
                        , Query.index 33 >> Query.has [ tag "h3", exactText "Rendered text" ]
                        ]
        , test "the scheduler, not sent yet sample is the scheduler switch marked as not sent yet" <|
            \_ ->
                shown
                    |> byCaption "scheduler, not sent yet"
                    |> Query.find [ dataPiece "scheduler" ]
                    |> Expect.all
                        [ Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Not sent yet" ]
                        , Query.hasNot [ dataPart "refused" ]
                        ]
        , test "the scheduler refused sample is the scheduler switch with why the press was not applied" <|
            \_ ->
                shown
                    |> byCaption "scheduler refused"
                    |> Query.find [ dataPiece "scheduler" ]
                    |> Expect.all
                        [ Query.find [ dataPart "refused" ] >> Query.has [ exactText "Not applied: docket is stopping" ]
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
        , test "the backlog project sample has two epics and No epic, one epic's bead with a bead under it" <|
            \_ ->
                shown
                    |> byCaption "backlog project"
                    |> Query.find [ dataPiece "backlog-project" ]
                    |> Expect.all
                        [ Query.has [ dataState "listed" ]
                        , Query.find [ dataPart "name" ] >> Query.has [ exactText "shop" ]
                        , Query.findAll [ dataPart "group" ] >> Query.count (Expect.equal 3)
                        , Query.findAll [ dataPart "heading" ] >> Query.count (Expect.equal 3)
                        , Query.findAll [ dataBelow ] >> Query.count (Expect.equal 3)

                        -- The first list below is the epic's own, as the epic with beads
                        -- stands before the one without.
                        , Query.findAll [ dataBelow ]
                            >> Query.index 0
                            >> Expect.all
                                [ Query.children [ containing [ dataPart "bead" ] ] >> Query.count (Expect.atLeast 2)
                                , Query.children [ containing [ dataBelow ] ] >> Query.count (Expect.equal 1)
                                ]
                        , Query.findAll [ tag "p", dataBelow ] >> linesRead [ "No unclosed beads" ]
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
        , describe "what a new Backlog sample can send is the guide's one message, which changes nothing"
            (List.map
                (\( name, ( caption, control ), sent ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> control
                                |> Event.simulate sent
                                |> Event.expect ()
                )
                [ ( "the scheduler's button, not sent yet", ( "scheduler, not sent yet", Query.find [ tag "button" ] ), Event.click )
                , ( "the scheduler's button, refused", ( "scheduler refused", Query.find [ tag "button" ] ), Event.click )
                , ( "typing a label", ( "find by label", Query.find [ dataPart "find" ] ), Event.input "more" )
                , ( "Start work on selected", ( "selected", Query.find [ tag "button" ] ), Event.click )
                , ( "folding a project", ( "backlog project", Query.find [ dataPart "header" ] ), Event.click )
                , ( "unfolding a project", ( "backlog project, folded", Query.find [ dataPart "header" ] ), Event.click )
                , ( "ticking a bead", ( "backlog project", first [ tag "input" ] ), Event.click )
                , ( "a bead's id", ( "backlog project", first [ dataPart "bead-link" ] ), Event.click )
                , ( "pressing a bead", ( "backlog project", first [ dataPart "bead" ] ), Event.click )
                , ( "a priority button", ( "backlog project", first [ dataPart "priority" ] ), Event.click )
                , ( "a priority choice", ( "backlog project", Query.find [ dataPart "choices" ] >> first [ tag "button" ] ), Event.click )
                , ( "the session's button", ( "backlog project", Query.find [ dataPart "session" ] ), Event.click )
                ]
            )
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


first : List Test.Html.Selector.Selector -> Query.Single msg -> Query.Single msg
first selectors =
    Query.findAll selectors >> Query.index 0
