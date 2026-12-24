module Fixtures exposing (board, card, cardWithDetail, countReads, filedPage, fresh, session)

import Board exposing (Status(..))
import Expect
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import RichText
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText)


fresh : Main.Model
fresh =
    Main.init { page = "page-1", pageBuild = "build-1", report = Nothing, view = "board", unsent = Nothing } |> Tuple.first


card : Board.Card
card =
    { id = "c1"
    , source = "story-1"
    , briefing = "the server story; the docs carry on"
    , briefingDoc = RichText.fromText "the server story; the docs carry on"
    , question = "Which port?"
    , options = [ "8080", "9090" ]
    , recommendation = "Use 8080"
    , why = "It is free on every machine."
    , whyDoc = RichText.fromText "It is free on every machine."
    , details = []
    , status = Open
    , answer = ""
    , kind = ""
    }


cardWithDetail : Board.Card
cardWithDetail =
    { card | details = [ { title = "Today", body = "We use 4747.", bodyDoc = RichText.fromText "We use 4747.", option = Nothing } ] }


session : List Board.Card -> Board.Session
session cards =
    { session = "s1", project = "/work/p", cards = cards, waiting = Nothing }


board : Board.Board
board =
    { notifications = Nothing, undo = Nothing, seq = 1, home = "", prefixes = [], units = [], sessions = [ session [ cardWithDetail ] ] }


{-| The page in the record that filing a report from this model would store, null
when none is stored. The report box is given a text so that there is a report to
file; the page does not carry the box.
-}
filedPage : Main.Scroll -> Main.Model -> Encode.Value
filedPage scroll model =
    let
        box : Maybe Main.Reporter
        box =
            (Main.update Main.ReportOpened model |> Tuple.first).reporter
                |> Maybe.map (\reporter -> { reporter | text = "filed" })
    in
    Main.reportStoreFor { model | reporter = box } (Main.ReportScrolled scroll)
        |> List.head
        |> Maybe.andThen (Decode.decodeValue (Decode.at [ "put", "page" ] Decode.string) >> Result.toMaybe)
        |> Maybe.andThen (Decode.decodeString Decode.value >> Result.toMaybe)
        |> Maybe.withDefault Encode.null


{-| A stack's count part: its figure, then its label "answered".
-}
countReads : String -> Query.Single msg -> Expect.Expectation
countReads figure =
    Query.children []
        >> Expect.all
            [ Query.index 0 >> Query.has [ attribute (Html.Attributes.attribute "data-part" "figure"), exactText figure ]
            , Query.index 1 >> Query.has [ attribute (Html.Attributes.attribute "data-part" "label"), exactText "answered" ]
            ]
