module Backlog.HoldingChainTest exposing (suite)

{-| What waits behind an entry of the list of what holds the backlog back,
unfolded under it.
-}

import Backlog.BacklogFixtures exposing (ariaExpanded, opened, reportArrives, restoring)
import Backlog.BacklogSection as BacklogSection
import Expect
import Fixtures exposing (emptyBacklog, emptyProject)
import Html.Attributes
import Page.Modals as Modals
import Page.Page as Page
import State.Snapshot.Backlog as Backlog
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, tag)
import TestPage exposing (update, viewing)
import TestQuery exposing (dataPart)


suite : Test
suite =
    describe "what waits behind an entry"
        [ unfolding
        , keeping
        ]


unfolding : Test
unfolding =
    describe "its number behind"
        [ test "is a button that says the rows are not shown" <|
            \_ ->
                chained
                    |> viewing
                    |> Query.find [ tag "button", dataPart "unfold" ]
                    |> Expect.all
                        [ Query.has [ exactText "2 behind", ariaExpanded "false", attribute (Html.Attributes.type_ "button") ]
                        , \_ -> chained |> viewing |> Query.hasNot [ dataPart "row" ]
                        ]
        , test "pressed, shows each bead under the one it waits for" <|
            \_ ->
                pressed "al-1" chained
                    |> Expect.all
                        [ viewing >> Query.find [ tag "button", dataPart "unfold" ] >> Query.has [ ariaExpanded "true" ]
                        , rowsUnder "al-1" [ ( "al-2", "Pick a font" ) ]
                        , rowsUnder "al-2" [ ( "al-3", "Ship it" ) ]
                        ]
        , test "pressed again, shows no row" <|
            \_ ->
                chained
                    |> pressed "al-1"
                    |> pressed "al-1"
                    |> viewing
                    |> Query.hasNot [ dataPart "row" ]
        , test "shows siblings in the order of the reply" <|
            \_ ->
                drawn [ entry "al-1" [ row "al-9" "Ship it" "al-1", row "al-4" "Draw it" "al-1" ] ]
                    |> pressed "al-1"
                    |> rowsUnder "al-1" [ ( "al-9", "Ship it" ), ( "al-4", "Draw it" ) ]
        , test "a row's id opens that bead in the entry's project" <|
            \_ ->
                pressed "al-1" chained
                    |> viewing
                    |> Query.find [ attribute (Html.Attributes.attribute "data-bead" "al-3") ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "al-3" "/w/alpha"))
        , test "several entries stay open at once, a bead behind two under both" <|
            \_ ->
                drawn [ entry "al-1" [ row "al-3" "Ship it" "al-1" ], entry "al-2" [ row "al-3" "Ship it" "al-2" ] ]
                    |> pressed "al-1"
                    |> pressed "al-2"
                    |> Expect.all
                        [ rowsUnder "al-1" [ ( "al-3", "Ship it" ) ]
                        , rowsUnder "al-2" [ ( "al-3", "Ship it" ) ]
                        ]
        , test "the press is listed in a report's history" <|
            \_ ->
                pressed "al-1" chained
                    |> Page.messages
                    |> Expect.equal [ "BacklogLoaded", "HoldingToggled" ]
        ]


keeping : Test
keeping =
    describe "an open entry"
        [ test "stays open over a later read, with its new rows" <|
            \_ ->
                chained
                    |> pressed "al-1"
                    |> read [ entry "al-1" (chain ++ [ row "al-4" "Draw it" "al-3" ]) ]
                    |> rowsUnder "al-3" [ ( "al-4", "Draw it" ) ]
        , test "that left the list is folded when it is back" <|
            \_ ->
                chained
                    |> pressed "al-1"
                    |> read []
                    |> read [ entry "al-1" chain ]
                    |> viewing
                    |> Query.hasNot [ dataPart "row" ]
        , test "is folded after a read without a list" <|
            \_ ->
                chained
                    |> pressed "al-1"
                    |> update (loadedMsg Nothing)
                    |> read [ entry "al-1" chain ]
                    |> viewing
                    |> Query.hasNot [ dataPart "row" ]
        , test "is open on the page a report saved" <|
            \_ ->
                restoring
                    |> update (reportArrives (pressed "al-1" chained))
                    |> rowsUnder "al-2" [ ( "al-3", "Ship it" ) ]
        ]


chain : List Backlog.Behind
chain =
    [ row "al-2" "Pick a font" "al-1", row "al-3" "Ship it" "al-2" ]


chained : Page.Model
chained =
    drawn [ entry "al-1" chain ]


row : String -> String -> String -> Backlog.Behind
row beadId title under =
    { id = beadId, title = title, under = under }


entry : String -> List Backlog.Behind -> Backlog.Entry
entry beadId behind =
    { project = "/w/alpha", id = beadId, title = "Fix fonts", standing = Nothing, behind = behind }


loadedMsg : Maybe (List Backlog.Entry) -> Page.Msg
loadedMsg holding =
    Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Ok { emptyBacklog | projects = [ emptyProject ], holding = holding }))


read : List Backlog.Entry -> Page.Model -> Page.Model
read entries =
    update (loadedMsg (Just entries))


drawn : List Backlog.Entry -> Page.Model
drawn entries =
    read entries (opened "backlog" Nothing)


pressed : String -> Page.Model -> Page.Model
pressed beadId =
    update (Page.BacklogSectionMsg (BacklogSection.HoldingToggled { project = "/w/alpha", id = beadId }))


{-| The rows one level under the bead, an entry's or a row's, by id and title.
-}
rowsUnder : String -> List ( String, String ) -> Page.Model -> Expect.Expectation
rowsUnder beadId rows =
    viewing
        >> Query.findAll [ attribute (Html.Attributes.attribute "data-bead" beadId) ]
        >> Query.index 0
        >> Query.children [ dataPart "rows" ]
        >> Query.index 0
        >> Query.children []
        >> Expect.all
            (Query.count (Expect.equal (List.length rows))
                :: List.indexedMap
                    (\index ( id, title ) ->
                        Query.index index
                            >> Expect.all
                                [ Query.has [ attribute (Html.Attributes.attribute "data-bead" id) ]
                                , Query.children [ dataPart "id" ] >> Query.first >> Query.has [ exactText id ]
                                , Query.children [ dataPart "title" ] >> Query.first >> Query.has [ exactText title ]
                                ]
                    )
                    rows
            )
