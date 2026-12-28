module Page.BeadPanelTest exposing (suite)

import Connection.Requests as Requests
import Expect
import Fixtures exposing (card, emptyBoard, emptySession)
import Json.Decode as Decode
import Kit.RichText as RichText
import Main
import Page.Modals as Modals
import Page.Page as Page
import State.Snapshot as Snapshot
import State.Snapshot.Bead as Bead exposing (Bead)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (containing, exactText, text)
import TestPage exposing (apply, flags, update, viewing)
import TestQuery exposing (dataPart, dataPiece, dataState)
import Threads.Threads as Threads


suite : Test
suite =
    describe "the bead panel"
        [ linksInBoard
        , opening
        , arriving
        , closing
        , escape
        , outsideClicks
        , persistence
        ]


linksInBoard : Test
linksInBoard =
    describe "ids in the board"
        [ test "the ids of known prefixes in an ask are links and an unknown one is not" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c1" ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.equal 2)
                        , Query.has [ dataPart "bead-link", exactText "sh-12" ]
                        , Query.has [ dataPart "bead-link", exactText "bl-3.1" ]
                        , Query.hasNot [ dataPart "bead-link", exactText "x-12" ]
                        , Query.has [ text "x-12" ]
                        ]
        , test "clicking an id of the ask's own project opens it with that project" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c1" ]
                    |> Query.find [ dataPart "bead-link", containing [ exactText "sh-12" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"))
        , test "clicking an id of another known project opens it with the ask's project" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c1" ]
                    |> Query.find [ dataPart "bead-link", containing [ exactText "bl-3.1" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "bl-3.1" "/work/shop"))
        , test "an id in an ask of the other session opens with that session's project" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ cardId "c2" ]
                    |> Query.find [ dataPart "bead-link", containing [ exactText "sh-12" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/blog"))
        , test "an id in a source's briefing opens with the session's project" <|
            \_ ->
                viewing withBoard
                    |> Query.find [ dataPart "briefing", containingText "the cart, see" ]
                    |> Query.find [ dataPart "bead-link", containing [ exactText "sh-7" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "sh-7" "/work/shop"))
        , test "a board with no prefixes has no links" <|
            \_ ->
                viewing (update (TestPage.boardLoaded { linking | prefixes = [] }) TestPage.fresh)
                    |> Query.hasNot [ dataPart "bead-link" ]
        ]


opening : Test
opening =
    describe "BeadOpened"
        [ test "no panel is shown at first" <|
            \_ -> viewing withBoard |> Query.hasNot [ dataPiece "bead-panel" ]
        , test "it shows the panel loading, with the id" <|
            \_ ->
                viewing (update (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop")) withBoard)
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "loading" ]
                        , Query.find [ dataPart "id" ] >> Query.has [ exactText "sh-12" ]
                        ]
        , test "it asks for the bead with the page id and the project" <|
            \_ ->
                Main.requestsFor withBoard (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"))
                    |> Expect.equal [ Requests.beadRequest "page-1" "sh-12" "/work/shop" ]
        , test "opening another bead replaces the panel, loading again" <|
            \_ ->
                withBoard
                    |> update (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"))
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)))
                    |> update (Page.ModalsMsg (Modals.BeadOpened "bl-3.1" "/work/shop"))
                    |> viewing
                    |> Expect.all
                        [ Query.findAll [ dataPiece "bead-panel" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPiece "bead-panel" ] >> Query.has [ dataState "loading" ]
                        , Query.find [ dataPart "id" ] >> Query.has [ exactText "bl-3.1" ]
                        , Query.hasNot [ dataPart "title" ]
                        ]
        , test "opening a bead leaves the card, its typed text and focus as they were" <|
            \_ ->
                withBoard
                    |> update (Page.ThreadsMsg (Threads.CardFocused "c1"))
                    |> update (Page.ThreadsMsg (Threads.TypedChanged "c1" "maybe"))
                    |> update (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"))
                    |> Expect.all
                        [ focusOf >> Expect.equal (Just "c1")
                        , viewing >> Query.has [ cardId "c1" ]
                        ]
        ]


arriving : Test
arriving =
    describe "BeadLoaded"
        [ test "the bead shows its id, title, status and description" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)))
                    |> viewing
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "id" ] >> Query.has [ exactText "sh-12" ]
                        , Query.find [ dataPart "title" ] >> Query.has [ exactText "Ship the cart" ]
                        , Query.find [ dataPart "status" ] >> Query.has [ exactText "open" ]
                        , Query.find [ dataPart "description" ] >> Query.has [ text "Carts are kept a day." ]
                        , Query.hasNot [ dataPart "design" ]
                        , Query.hasNot [ dataPart "acceptance-criteria" ]
                        , Query.hasNot [ dataPart "notes" ]
                        ]
        , test "the fields the bead has are all shown" <|
            \_ ->
                opened
                    |> update
                        (Page.ModalsMsg
                            (Modals.BeadLoaded "sh-12"
                                (Ok { shopBead | design = Just "Use a cookie.", acceptanceCriteria = Just "Survives a reload.", notes = Just "Asked Monday." })
                            )
                        )
                    |> viewing
                    |> Expect.all
                        [ Query.find [ dataPart "design" ] >> Query.has [ text "Use a cookie." ]
                        , Query.find [ dataPart "acceptance-criteria" ] >> Query.has [ text "Survives a reload." ]
                        , Query.find [ dataPart "notes" ] >> Query.has [ text "Asked Monday." ]
                        ]
        , test "a bead whose fields are empty text shows no field element for them" <|
            \_ ->
                let
                    json : String
                    json =
                        """{"id":"sh-12","title":"Ship the cart","status":"open","description":"","design":"","acceptance_criteria":"","notes":""}"""
                in
                opened
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Decode.decodeString Bead.decoder json |> Result.mapError Decode.errorToString)))
                    |> viewing
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.hasNot [ dataPart "description" ]
                        , Query.hasNot [ dataPart "design" ]
                        , Query.hasNot [ dataPart "acceptance-criteria" ]
                        , Query.hasNot [ dataPart "notes" ]
                        ]
        , test "the decoder reads empty text as a part the bead lacks" <|
            \_ ->
                """{"id":"sh-12","title":"Ship the cart","status":"open","description":"","design":"","acceptance_criteria":"","notes":""}"""
                    |> Decode.decodeString Bead.decoder
                    |> Expect.equal (Ok { shopBead | description = Nothing })
        , test "a page saved with an open bead that has no labels still shows the bead, without labels" <|
            \_ ->
                """{"page":"page-0","board":{"seq":1,"sessions":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null,"bead":{"id":"sh-12","state":"shown","bead":{"id":"sh-12","title":"Ship the cart","status":"open"}}}"""
                    |> Decode.decodeString Page.modelDecoder
                    |> Result.map
                        (viewing
                            >> Query.find [ dataPiece "bead-panel" ]
                            >> Expect.all
                                [ Query.find [ dataPart "title" ] >> Query.has [ exactText "Ship the cart" ]
                                , Query.hasNot [ dataPart "labels" ]
                                ]
                        )
                    |> Result.withDefault (Expect.fail "the saved page did not decode")
        , test "an error shows the error text in the error state" <|
            \_ ->
                update (Page.ModalsMsg (Modals.BeadOpened "sh-99" "/work/shop")) withBoard
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-99" (Err "sh-99 was not found in /work/shop")))
                    |> viewing
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "error" ]
                        , Query.find [ dataPart "error" ] >> Query.has [ exactText "sh-99 was not found in /work/shop" ]
                        , Query.find [ dataPart "id" ] >> Query.has [ exactText "sh-99" ]
                        ]
        , test "an error for a bead the panel does not wait for leaves the panel unchanged" <|
            \_ ->
                let
                    shown : Page.Model
                    shown =
                        update (Page.ModalsMsg (Modals.BeadOpened "sh-99" "/work/shop")) withBoard
                            |> update (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"))
                            |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)))
                in
                shown
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-99" (Err "sh-99 was not found in /work/shop")))
                    |> viewing
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "id" ] >> Query.has [ exactText "sh-12" ]
                        , Query.find [ dataPart "title" ] >> Query.has [ exactText "Ship the cart" ]
                        , Query.hasNot [ dataPart "error" ]
                        ]
        , test "an error for a bead the panel still waits for does not replace a loading panel of another id" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-99" (Err "sh-99 was not found in /work/shop")))
                    |> viewing
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Query.has [ dataState "loading" ]
        , test "a bead that arrives after the panel was closed shows nothing" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg Modals.BeadClosed)
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)))
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-panel" ]
        , test "an arrival sets off no request" <|
            \_ ->
                Main.requestsFor opened (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead))) |> Expect.equal []
        ]


closing : Test
closing =
    describe "BeadClosed"
        [ test "it removes the panel while loading" <|
            \_ -> opened |> update (Page.ModalsMsg Modals.BeadClosed) |> viewing |> Query.hasNot [ dataPiece "bead-panel" ]
        , test "it removes the panel when shown" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)))
                    |> update (Page.ModalsMsg Modals.BeadClosed)
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-panel" ]
        , test "it removes the panel in error" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Err "nope")))
                    |> update (Page.ModalsMsg Modals.BeadClosed)
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-panel" ]
        , test "the close button sends BeadClosed" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)))
                    |> viewing
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Query.find [ dataPart "close" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg Modals.BeadClosed)
        , test "closing sets off no request" <|
            \_ -> Main.requestsFor opened (Page.ModalsMsg Modals.BeadClosed) |> Expect.equal []
        , test "a new board while the panel is open leaves the panel" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)))
                    |> update (TestPage.boardLoaded { linking | seq = 2 })
                    |> viewing
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Query.has [ dataState "shown" ]
        ]


escape : Test
escape =
    describe "EscapePressed"
        [ test "it closes the bead panel" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)))
                    |> update Page.EscapePressed
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-panel" ]
        , test "it closes the bead panel in error" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Err "x")))
                    |> update Page.EscapePressed
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-panel" ]
        , test "the focused card stays focused" <|
            \_ ->
                withBoard
                    |> update (Page.ThreadsMsg (Threads.CardFocused "c1"))
                    |> update (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"))
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)))
                    |> update Page.EscapePressed
                    |> Expect.all
                        [ focusOf >> Expect.equal (Just "c1")
                        , viewing >> Query.has [ cardId "c1" ]
                        ]
        , test "with nothing open it changes nothing" <|
            \_ ->
                update Page.EscapePressed withBoard
                    |> Page.encodeModel
                    |> Expect.equal (Page.encodeModel withBoard)
        , test "it sets off no request" <|
            \_ -> Main.requestsFor opened Page.EscapePressed |> Expect.equal []
        ]


outsideClicks : Test
outsideClicks =
    describe "clicks outside the bead"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        apply row.msgs withBoard
                            |> TestPage.outsideClicksHeard
                            |> Expect.equal row.heard
            )
            [ { name = "with no bead open they are not listened for", msgs = [], heard = False }
            , { name = "while a bead is loading they are listened for", msgs = [ Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop") ], heard = True }
            , { name = "while a bead is shown they are listened for", msgs = [ Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"), Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)) ], heard = True }
            , { name = "while a bead that could not be read is open they are listened for", msgs = [ Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"), Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Err "nope")) ], heard = True }
            , { name = "once the bead is closed they are no longer listened for", msgs = [ Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"), Page.ModalsMsg Modals.BeadClosed ], heard = False }
            ]
        )


persistence : Test
persistence =
    describe "the panel in a report"
        [ test "encodeModel and modelDecoder bring back a loading panel" <|
            \_ -> roundTripView opened |> Query.has [ dataPiece "bead-panel", dataState "loading" ]
        , test "encodeModel and modelDecoder bring back a shown panel with its fields" <|
            \_ ->
                roundTripView (opened |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead))))
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "title" ] >> Query.has [ exactText "Ship the cart" ]
                        , Query.find [ dataPart "description" ] >> Query.has [ text "Carts are kept a day." ]
                        ]
        , test "encodeModel and modelDecoder bring back an error panel with its text" <|
            \_ ->
                roundTripView (opened |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Err "sh-12 was not found in /work/shop"))))
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "error" ]
                        , Query.find [ dataPart "error" ] >> Query.has [ exactText "sh-12 was not found in /work/shop" ]
                        ]
        , test "a model with no panel decodes with no panel" <|
            \_ -> roundTripView withBoard |> Query.hasNot [ dataPiece "bead-panel" ]
        , test "the prefixes survive the round trip, so ids still link" <|
            \_ -> roundTripView withBoard |> Query.has [ dataPart "bead-link", exactText "sh-12" ]
        , test "the opening and the arrival show the open panel" <|
            \_ ->
                Main.restore
                    [ Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"), Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)) ]
                    withBoard
                    |> viewing
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "title" ] >> Query.has [ exactText "Ship the cart" ]
                        ]
        , test "an opening, an arrival and a close leave no panel" <|
            \_ ->
                Main.restore
                    [ Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"), Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)), Page.ModalsMsg Modals.BeadClosed ]
                    withBoard
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-panel" ]
        , test "the messages of an opening are kept in the history" <|
            \_ ->
                opened
                    |> update (Page.ModalsMsg (Modals.BeadLoaded "sh-12" (Ok shopBead)))
                    |> update Page.EscapePressed
                    |> Page.messages
                    |> List.drop 1
                    |> Expect.equal [ "BeadOpened", "BeadLoaded", "EscapePressed" ]
        ]


linking : Snapshot.Snapshot
linking =
    { emptyBoard
        | prefixes = [ "bl", "sh" ]
        , sessions =
            [ { emptySession
                | project = "/work/shop"
                , cards =
                    [ { card
                        | id = "c1"
                        , briefingDoc = RichText.fromText "the cart, see sh-7"
                        , question = "Does sh-12 need the flag from bl-3.1, or does x-12 cover it?"
                      }
                    ]
              }
            , { emptySession
                | session = "s2"
                , project = "/work/blog"
                , cards = [ { card | id = "c2", source = "story-2", briefingDoc = RichText.fromText "the blog", question = "Which title? sh-12 has a hint" } ]
              }
            ]
    }


withBoard : Page.Model
withBoard =
    update (TestPage.boardLoaded linking) (Main.init { flags | page = "page-1" } |> Tuple.first)


opened : Page.Model
opened =
    update (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop")) withBoard


shopBead : Bead
shopBead =
    { id = "sh-12"
    , title = "Ship the cart"
    , status = "open"
    , description = Just "Carts are kept a day."
    , design = Nothing
    , acceptanceCriteria = Nothing
    , notes = Nothing
    , labels = []
    }


roundTripView : Page.Model -> Query.Single Page.Msg
roundTripView m =
    Decode.decodeValue Page.modelDecoder (Page.encodeModel m)
        |> Result.withDefault TestPage.fresh
        |> viewing


focusOf : Page.Model -> Maybe String
focusOf m =
    Page.encodeModel m
        |> Decode.decodeValue (Decode.field "focused" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


cardId : String -> Test.Html.Selector.Selector
cardId name =
    Test.Html.Selector.id ("card-" ++ name)


containingText : String -> Test.Html.Selector.Selector
containingText s =
    Test.Html.Selector.containing [ text s ]
