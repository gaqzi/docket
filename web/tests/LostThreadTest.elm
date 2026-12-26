module LostThreadTest exposing (suite)

import Board exposing (Status(..))
import Dict
import Expect
import Fixtures
import Html
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, exactText, tag)


suite : Test
suite =
    describe "the thread being typed in goes"
        [ describe "a dialog opens that says why, with the question and the typed text"
            (List.map
                (\{ name, goes, says } ->
                    test name <|
                        \_ ->
                            typingIn "the old host"
                                |> applied goes
                                |> dialog
                                |> Expect.all
                                    [ Query.has [ exactText says ]
                                    , Query.has [ exactText "Which host?" ]
                                    , Query.find [ part "typed" ] >> Query.has [ exactText "the old host" ]
                                    ]
                )
                [ { name = "withdrawn", goes = withdrawn, says = withdrawnNotice }
                , { name = "sent from another page", goes = changed [ { c1 | status = Sent, answer = "yes" }, c2 ], says = "This thread was sent from another page while you were typing" }
                , { name = "missing from a whole board", goes = Main.BoardLoaded Nothing (Ok (boardAt 2 [ c2 ])), says = withdrawnNotice }
                , { name = "withdrawn in a whole board", goes = Main.BoardLoaded Nothing (Ok (boardAt 2 [ { c1 | status = Withdrawn }, c2 ])), says = withdrawnNotice }
                , { name = "its session removed from another page", goes = Main.BoardChanged Nothing removedBoard, says = withdrawnNotice }
                ]
            )
        , test "it takes the focus and the typing off the thread" <|
            \_ ->
                lostModel
                    |> Expect.all [ .focused >> Expect.equal Nothing, .typing >> Expect.equal Nothing, .typed >> Dict.get "c1" >> Expect.equal Nothing ]
        , describe "with nothing typed the dialog opens without the typed text's part"
            (List.map
                (\typed ->
                    test ("\"" ++ typed ++ "\"") <|
                        \_ ->
                            typingIn typed
                                |> applied withdrawn
                                |> dialog
                                |> Expect.all
                                    [ Query.has [ exactText withdrawnNotice ]
                                    , Query.hasNot [ part "typed" ]
                                    ]
                )
                [ "", "  " ]
            )
        , describe "no dialog opens"
            [ test "with the thread focused and the cursor not in its field" <|
                \_ ->
                    typingIn "the old host"
                        |> applied (Main.FieldBlurred "c1")
                        |> applied withdrawn
                        |> Expect.all [ .lost >> Expect.equal Nothing, .focused >> Expect.equal Nothing ]
            , test "when another thread goes, and the typing goes on" <|
                \_ ->
                    typingIn "the old host"
                        |> applied (changed [ c1, { c2 | status = Withdrawn } ])
                        |> Expect.all [ .lost >> Expect.equal Nothing, .typing >> Expect.equal (Just "c1") ]
            ]
        , describe "while it is open"
            [ test "no key does anything, bar Esc" <|
                \_ ->
                    [ "j", "a", "?", "~", "Enter", " ", "u", "b" ]
                        |> List.concatMap (pressed (settled lostModel))
                        |> Expect.equal []
            , test "Esc does nothing before it has been open for its first 500 ms" <|
                \_ ->
                    pressed lostModel "Escape" |> Expect.equal []
            , test "Esc is ignored for 500 ms" <|
                \_ ->
                    Main.escapeIgnoredFor |> Expect.within (Expect.Absolute 0) 500
            , test "Esc closes it after that" <|
                \_ ->
                    pressed (settled lostModel) "Escape" |> Expect.equal [ Main.LostThreadClosed ]
            , test "an Esc held down from before does not" <|
                \_ ->
                    settled lostModel
                        |> keyed (( "repeat", Encode.bool True ) :: keyFields "Escape")
                        |> Expect.equal []
            , test "the end of an earlier dialog's 500 ms does not count for it" <|
                \_ ->
                    pressed (applied (Main.LostThreadEscapable "c9") lostModel) "Escape" |> Expect.equal []
            , test "the page behind it is inert" <|
                \_ ->
                    ( isInert lostModel, isInert (typingIn "the old host") )
                        |> Expect.equal ( True, False )
            , test "a click outside an open bead does not close the bead" <|
                \_ ->
                    applied (Main.BeadOpened "sh-1" "/work/shop") lostModel
                        |> Main.outsideClicksHeard
                        |> Expect.equal False
            , test "a report's page keeps it" <|
                \_ ->
                    Main.encodeModel lostModel
                        |> Decode.decodeValue Main.modelDecoder
                        |> Result.map .lost
                        |> Expect.equal (Ok (Just { card = "c1", question = "Which host?", typed = "the old host", sent = False, escapable = False }))
            ]
        , test "its OK button closes it at once, and the Tab key does not reach the button" <|
            \_ ->
                dialog lostModel
                    |> Query.find [ tag "button" ]
                    |> Expect.all
                        [ Query.has [ exactText "OK", attribute (Html.Attributes.tabindex -1) ]
                        , Event.simulate Event.click >> Event.expect Main.LostThreadClosed
                        ]
        , test "once closed, keys work again" <|
            \_ ->
                pressed (applied Main.LostThreadClosed lostModel) "j"
                    |> Expect.equal [ Main.CardMoved "c2" ]
        ]


withdrawnNotice : String
withdrawnNotice =
    "This thread was withdrawn while you were typing"


c1 : Board.Card
c1 =
    question "c1" "Which host?"


c2 : Board.Card
c2 =
    question "c2" "Which port?"


question : String -> String -> Board.Card
question id asked =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { card | id = id, question = asked }


boardAt : Int -> List Board.Card -> Board.Board
boardAt seq cards =
    let
        board : Board.Board
        board =
            Fixtures.board
    in
    { board | seq = seq, sessions = [ Fixtures.session cards ] }


changed : List Board.Card -> Main.Msg
changed cards =
    Main.BoardChanged Nothing (boardAt 2 cards)


withdrawn : Main.Msg
withdrawn =
    changed [ { c1 | status = Withdrawn } ]


removedBoard : Board.Board
removedBoard =
    let
        board : Board.Board
        board =
            boardAt 2 []
    in
    { board | sessions = List.map (\s -> { s | removed = True }) board.sessions }


typingIn : String -> Main.Model
typingIn words =
    Fixtures.fresh
        |> applied (Main.BoardLoaded Nothing (Ok (boardAt 1 [ c1, c2 ])))
        |> applied (Main.FieldFocused "c1")
        |> applied (Main.TypedChanged "c1" words)


lostModel : Main.Model
lostModel =
    typingIn "the old host" |> applied withdrawn


settled : Main.Model -> Main.Model
settled =
    applied (Main.LostThreadEscapable "c1")


applied : Main.Msg -> Main.Model -> Main.Model
applied msg model =
    Main.update msg model |> Tuple.first


{-| The messages the page's two key listeners send for the key.
-}
pressed : Main.Model -> String -> List Main.Msg
pressed model key =
    keyed (keyFields key) model


keyed : List ( String, Encode.Value ) -> Main.Model -> List Main.Msg
keyed fields model =
    [ Main.keyDecoder model, Main.cardKeyDecoder model ]
        |> List.filterMap (\decoder -> Decode.decodeValue decoder (Encode.object fields) |> Result.toMaybe)


keyFields : String -> List ( String, Encode.Value )
keyFields key =
    [ ( "key", Encode.string key )
    , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
    ]


dialog : Main.Model -> Query.Single Main.Msg
dialog model =
    Html.div [] (Main.document model).body
        |> Query.fromHtml
        |> Query.find [ attribute (Html.Attributes.attribute "role" "alertdialog") ]


isInert : Main.Model -> Bool
isInert model =
    Main.view model
        |> Query.fromHtml
        |> Query.has [ attribute (Html.Attributes.attribute "inert" "") ]
        |> (==) Expect.pass


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
