module Trends.Dates exposing (writtenDate, writtenDay)

{-| How Trends writes a day docket gives as "2026-03-02".
-}


{-| The day of the month and the month's name of a day as "2026-03-02".
-}
writtenDate : String -> ( String, String )
writtenDate day =
    case List.filterMap String.toInt (String.split "-" day) of
        [ _, month, dayOfMonth ] ->
            ( String.fromInt dayOfMonth
            , List.head (List.drop (month - 1) months) |> Maybe.withDefault ""
            )

        _ ->
            ( day, "" )


months : List String
months =
    [ "January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December" ]


{-| A day as "2026-03-02" as it is written: "2 March".
-}
writtenDay : String -> String
writtenDay day =
    let
        ( dayOfMonth, month ) =
            writtenDate day
    in
    dayOfMonth ++ " " ++ month
