module Linkify exposing (Segment(..), split)

{-| Finds the bead ids of the known prefixes in a text.
-}


{-| A stretch of text: plain, or one bead id.
-}
type Segment
    = Plain String
    | BeadId String


{-| Splits a text into plain stretches and the ids that start with one of the
prefixes. An id is a prefix, "-", letters and digits, then any number of "."
and digits, bounded by characters that are not letters, digits or "-".
-}
split : List String -> String -> List Segment
split prefixes text =
    scan (List.map String.toList prefixes) [] True (String.toList text)


scan : List (List Char) -> List Char -> Bool -> List Char -> List Segment
scan prefixes plain atBoundary rest =
    case rest of
        [] ->
            flush plain []

        c :: more ->
            case idAt prefixes atBoundary rest of
                Just ( id, after ) ->
                    flush plain (BeadId (String.fromList id) :: scan prefixes [] False after)

                Nothing ->
                    scan prefixes (c :: plain) (isBoundary c) more


flush : List Char -> List Segment -> List Segment
flush plain segments =
    if List.isEmpty plain then
        segments

    else
        Plain (String.fromList (List.reverse plain)) :: segments


idAt : List (List Char) -> Bool -> List Char -> Maybe ( List Char, List Char )
idAt prefixes atBoundary rest =
    if atBoundary then
        prefixes |> List.filterMap (idAfterPrefix rest) |> List.head

    else
        Nothing


idAfterPrefix : List Char -> List Char -> Maybe ( List Char, List Char )
idAfterPrefix rest prefix =
    case dropPrefix prefix rest of
        Just ('-' :: tail) ->
            idTail tail
                |> Maybe.andThen
                    (\( tailChars, after ) ->
                        if startsBoundary after then
                            Just ( prefix ++ '-' :: tailChars, after )

                        else
                            Nothing
                    )

        _ ->
            Nothing


dropPrefix : List Char -> List Char -> Maybe (List Char)
dropPrefix prefix chars =
    case ( prefix, chars ) of
        ( [], _ ) ->
            Just chars

        ( p :: ps, c :: cs ) ->
            if p == c then
                dropPrefix ps cs

            else
                Nothing

        _ ->
            Nothing


{-| The letters and digits after the hyphen, then the dotted digit parts.
-}
idTail : List Char -> Maybe ( List Char, List Char )
idTail chars =
    case spanWhile Char.isAlphaNum chars of
        ( [], _ ) ->
            Nothing

        ( word, after ) ->
            Just (dotted word after)


dotted : List Char -> List Char -> ( List Char, List Char )
dotted taken rest =
    case rest of
        '.' :: more ->
            case spanWhile Char.isDigit more of
                ( [], _ ) ->
                    ( taken, rest )

                ( digits, after ) ->
                    dotted (taken ++ '.' :: digits) after

        _ ->
            ( taken, rest )


spanWhile : (Char -> Bool) -> List Char -> ( List Char, List Char )
spanWhile keep chars =
    case chars of
        c :: more ->
            if keep c then
                Tuple.mapFirst ((::) c) (spanWhile keep more)

            else
                ( [], chars )

        [] ->
            ( [], [] )


startsBoundary : List Char -> Bool
startsBoundary chars =
    case chars of
        c :: _ ->
            isBoundary c

        [] ->
            True


isBoundary : Char -> Bool
isBoundary c =
    not (Char.isAlphaNum c || c == '-')
