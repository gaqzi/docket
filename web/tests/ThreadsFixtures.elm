module ThreadsFixtures exposing (answeredC1, decodedFrom, onWork, sentC1)

import Board exposing (Status(..))
import Fixtures exposing (card)
import Json.Decode as Decode
import Main
import TestPage exposing (flags)


onWork : Main.Model
onWork =
    Main.init { flags | view = "work" } |> Tuple.first


{-| The page decoded from what this one saves.
-}
decodedFrom : Main.Model -> Main.Model
decodedFrom m =
    Main.encodeModel m
        |> Decode.decodeValue Main.modelDecoder
        |> Result.withDefault TestPage.fresh


answeredC1 : Board.Card
answeredC1 =
    { card | id = "c1", status = Answered, answer = "8080" }


sentC1 : Board.Card
sentC1 =
    { answeredC1 | status = Sent }
