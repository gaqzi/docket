module Trends.Amount exposing (amount, tenths)

{-| How the Trends section writes a number.
-}


{-| A number as the section writes it: minutes in whole minutes, from 600 in
whole hours; tokens in thousands, millions or billions.
-}
amount : String -> Float -> String
amount unit value =
    if unit == "minutes" then
        if round value >= 600 then
            String.fromInt (round (value / 60)) ++ " h"

        else
            String.fromInt (round value) ++ " min"

    else if value >= 9.995e8 then
        -- Each unit starts where the one below would round up to it.
        tenths (value / 1.0e9) ++ "B"

    else if value >= 9.995e7 then
        String.fromInt (round (value / 1.0e6)) ++ "M"

    else if value >= 9.995e5 then
        tenths (value / 1.0e6) ++ "M"

    else if value >= 999.5 then
        String.fromInt (round (value / 1000)) ++ "k"

    else
        String.fromInt (round value)


{-| The value with one decimal.
-}
tenths : Float -> String
tenths value =
    let
        counted : Int
        counted =
            round (value * 10)
    in
    String.fromInt (counted // 10) ++ "." ++ String.fromInt (modBy 10 counted)
