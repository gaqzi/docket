module Threads.LostThreadTest exposing (suite)

import Dict
import Expect
import Fixtures
import Html
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Page.Modals as Modals
import Page.Page as Page
import Page.PageKeys as PageKeys
import Page.PageView as PageView
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, tag)
import TestPage exposing (update, viewing)
import TestQuery exposing (dataPart)
import Threads.LostThread as LostThread
import Threads.Threads as Threads


suite : Test
suite =
    describe "the thread being typed in goes"
        [ describe "a dialog opens that says why, with the question and the typed text"
            (List.map
                (\{ name, goes, says } ->
                    test name <|
                        \_ ->
                            typingIn "the old host"
                                |> update goes
                                |> dialog
                                |> Expect.all
                                    [ Query.has [ exactText says ]
                                    , Query.has [ exactText "Which host?" ]
                                    , Query.find [ dataPart "typed" ] >> Query.has [ exactText "the old host" ]
                                    ]
                )
                [ { name = "withdrawn", goes = withdrawn, says = withdrawnNotice }
                , { name = "sent from another page", goes = changed [ { c1 | status = Sent, answer = "yes" }, c2 ], says = "This thread was sent from another page while you were typing" }
                , { name = "missing from a whole board", goes = TestPage.boardLoaded (boardAt 2 [ c2 ]), says = withdrawnNotice }
                , { name = "withdrawn in a whole board", goes = TestPage.boardLoaded (boardAt 2 [ { c1 | status = Withdrawn }, c2 ]), says = withdrawnNotice }
                , { name = "its session removed from another page", goes = TestPage.boardChanged removedBoard, says = withdrawnNotice }
                ]
            )
        , test "it takes the focus and the typing off the thread" <|
            \_ ->
                lostModel
                    |> Expect.all [ .threads >> .focused >> Expect.equal Nothing, .threads >> .typing >> Expect.equal Nothing, .threads >> .typed >> Dict.get "c1" >> Expect.equal Nothing ]
        , describe "with nothing typed the dialog opens without the typed text's part"
            (List.map
                (\typed ->
                    test ("\"" ++ typed ++ "\"") <|
                        \_ ->
                            typingIn typed
                                |> update withdrawn
                                |> dialog
                                |> Expect.all
                                    [ Query.has [ exactText withdrawnNotice ]
                                    , Query.hasNot [ dataPart "typed" ]
                                    ]
                )
                [ "", "  " ]
            )
        , describe "no dialog opens"
            [ test "with the thread focused and the cursor not in its field" <|
                \_ ->
                    typingIn "the old host"
                        |> update (Page.ThreadsMsg (Threads.FieldBlurred "c1"))
                        |> update withdrawn
                        |> Expect.all [ .lost >> Expect.equal Nothing, .threads >> .focused >> Expect.equal Nothing ]
            , test "when another thread goes, and the typing goes on" <|
                \_ ->
                    typingIn "the old host"
                        |> update (changed [ c1, { c2 | status = Withdrawn } ])
                        |> Expect.all [ .lost >> Expect.equal Nothing, .threads >> .typing >> Expect.equal (Just "c1") ]
            ]
        , describe "while it is open"
            [ test "no key does anything, bar Esc" <|
                \_ ->
                    [ "j", "a", "?", "~", "Enter", " ", "u", "b" ]
                        |> List.concatMap (pressed (settled lostModel))
                        |> Expect.equal []
            , test "Shift+N does not open the start form" <|
                \_ ->
                    settled lostModel
                        |> keyed (( "shiftKey", Encode.bool True ) :: keyFields "N")
                        |> Expect.equal []
            , test "Esc does nothing before it has been open for its first 500 ms" <|
                \_ ->
                    pressed lostModel "Escape" |> Expect.equal []
            , test "Esc is ignored for 500 ms" <|
                \_ ->
                    LostThread.escapeIgnoredFor |> Expect.within (Expect.Absolute 0) 500
            , test "Esc closes it after that" <|
                \_ ->
                    pressed (settled lostModel) "Escape" |> Expect.equal [ Page.LostThreadMsg LostThread.LostThreadClosed ]
            , test "an Esc held down from before does not" <|
                \_ ->
                    settled lostModel
                        |> keyed (( "repeat", Encode.bool True ) :: keyFields "Escape")
                        |> Expect.equal []
            , test "the end of an earlier dialog's 500 ms does not count for it" <|
                \_ ->
                    pressed (update (Page.LostThreadMsg (LostThread.LostThreadEscapable "c9")) lostModel) "Escape" |> Expect.equal []
            , test "the page behind it is inert" <|
                \_ ->
                    ( isInert lostModel, isInert (typingIn "the old host") )
                        |> Expect.equal ( True, False )
            , test "a click outside an open bead does not close the bead" <|
                \_ ->
                    update (Page.ModalsMsg (Modals.BeadOpened "sh-1" "/work/shop")) lostModel
                        |> TestPage.outsideClicksHeard
                        |> Expect.equal False
            , test "a report's page keeps it" <|
                \_ ->
                    Page.encodeModel lostModel
                        |> Decode.decodeValue Page.modelDecoder
                        |> Result.map .lost
                        |> Expect.equal (Ok (Just { card = "c1", question = "Which host?", typed = "the old host", sent = False, escapable = False }))
            ]
        , test "its OK button closes it at once, and the Tab key does not reach the button" <|
            \_ ->
                dialog lostModel
                    |> Query.find [ tag "button" ]
                    |> Expect.all
                        [ Query.has [ exactText "OK", attribute (Html.Attributes.tabindex -1) ]
                        , Event.simulate Event.click >> Event.expect (Page.LostThreadMsg LostThread.LostThreadClosed)
                        ]
        , test "once closed, keys work again" <|
            \_ ->
                pressed (update (Page.LostThreadMsg LostThread.LostThreadClosed) lostModel) "j"
                    |> Expect.equal [ Page.ThreadsMsg (Threads.CardMoved "c2") ]
        ]


withdrawnNotice : String
withdrawnNotice =
    "This thread was withdrawn while you were typing"


c1 : Snapshot.Card
c1 =
    question "c1" "Which host?"


c2 : Snapshot.Card
c2 =
    question "c2" "Which port?"


question : String -> String -> Snapshot.Card
question id asked =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    -- no briefing, which would be a stop of its own
    { card | id = id, question = asked, briefingDoc = [] }


boardAt : Int -> List Snapshot.Card -> Snapshot.Snapshot
boardAt seq cards =
    let
        board : Snapshot.Snapshot
        board =
            Fixtures.board
    in
    { board | seq = seq, sessions = [ Fixtures.session cards ] }


changed : List Snapshot.Card -> Page.Msg
changed cards =
    TestPage.boardChanged (boardAt 2 cards)


withdrawn : Page.Msg
withdrawn =
    changed [ { c1 | status = Withdrawn } ]


removedBoard : Snapshot.Snapshot
removedBoard =
    let
        board : Snapshot.Snapshot
        board =
            boardAt 2 []
    in
    { board | sessions = List.map (\s -> { s | removed = True }) board.sessions }


typingIn : String -> Page.Model
typingIn words =
    TestPage.fresh
        |> update (TestPage.boardLoaded (boardAt 1 [ c1, c2 ]))
        |> update (Page.ThreadsMsg (Threads.FieldFocused "c1"))
        |> update (Page.ThreadsMsg (Threads.TypedChanged "c1" words))


lostModel : Page.Model
lostModel =
    typingIn "the old host" |> update withdrawn


settled : Page.Model -> Page.Model
settled =
    update (Page.LostThreadMsg (LostThread.LostThreadEscapable "c1"))


{-| The messages the page's two key listeners send for the key.
-}
pressed : Page.Model -> String -> List Page.Msg
pressed model key =
    keyed (keyFields key) model


keyed : List ( String, Encode.Value ) -> Page.Model -> List Page.Msg
keyed fields model =
    [ PageKeys.keyDecoder model, PageKeys.cardKeyDecoder model ]
        |> List.filterMap (\decoder -> Decode.decodeValue decoder (Encode.object fields) |> Result.toMaybe)


keyFields : String -> List ( String, Encode.Value )
keyFields key =
    [ ( "key", Encode.string key )
    , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
    ]


dialog : Page.Model -> Query.Single Page.Msg
dialog model =
    Html.div [] (PageView.document model).body
        |> Query.fromHtml
        |> Query.find [ attribute (Html.Attributes.attribute "role" "alertdialog") ]


isInert : Page.Model -> Bool
isInert model =
    viewing model
        |> Query.has [ attribute (Html.Attributes.attribute "inert" "") ]
        |> (==) Expect.pass
