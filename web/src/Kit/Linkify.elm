module Kit.Linkify exposing (Segment(..), split)

{-| Finds the file paths and the bead ids of the known prefixes in a text.
-}


{-| A stretch of text: plain, one bead id, or one file path. A file path holds
the text as written (with its line, if any), the path without the line, and
the line.
-}
type Segment
    = Plain String
    | BeadId String
    | FilePath { text : String, path : String, line : Maybe Int }


{-| Splits a text into plain stretches, file paths and the ids that start with
one of the prefixes. An id is a prefix, "-", letters and digits, then any
number of "." and digits, bounded by characters that are not letters, digits
or "-". A path has a "/" and an extension; an absolute one links only under
the project. A path, tried first, swallows a bead id inside it.

Docket has the same rule for paths, in internal/richtext/paths.go: add a case to
Kit.PathCases with any change to it.

-}
split : String -> List String -> String -> List Segment
split project prefixes text =
    scan project (List.map String.toList prefixes) [] [] Nothing (String.toList text)


scan : String -> List (List Char) -> List Segment -> List Char -> Maybe Char -> List Char -> List Segment
scan project prefixes done plain before rest =
    case rest of
        [] ->
            List.reverse (flush plain done)

        c :: more ->
            case pathAt project before rest of
                Just ( segment, after ) ->
                    scan project prefixes (segment :: flush plain done) [] (Just 'x') after

                Nothing ->
                    case idAt prefixes (startsBead before) rest of
                        Just ( id, after ) ->
                            scan project prefixes (BeadId (String.fromList id) :: flush plain done) [] (Just 'x') after

                        Nothing ->
                            scan project prefixes done (c :: plain) (Just c) more


startsBead : Maybe Char -> Bool
startsBead before =
    Maybe.withDefault True (Maybe.map isBoundary before)


{-| A path starts where the character before is neither part of a path nor a
colon, so "see:web/a.go" and the tail of a url are not paths.
-}
pathAt : String -> Maybe Char -> List Char -> Maybe ( Segment, List Char )
pathAt project before rest =
    if Maybe.withDefault True (Maybe.map (\c -> not (isPathChar c) && c /= ':') before) then
        let
            path : String
            path =
                String.fromList (trimDots (Tuple.first (spanWhile isPathChar rest)))
        in
        if isFilePath project path then
            Just (withLine path (List.drop (String.length path) rest))

        else
            Nothing

    else
        Nothing


withLine : String -> List Char -> ( Segment, List Char )
withLine path after =
    case after of
        ':' :: more ->
            case spanWhile Char.isDigit more of
                ( [], _ ) ->
                    ( FilePath { text = path, path = path, line = Nothing }, after )

                ( digits, rest ) ->
                    let
                        number : String
                        number =
                            String.fromList digits
                    in
                    ( FilePath { text = path ++ ":" ++ number, path = path, line = String.toInt number }, rest )

        _ ->
            ( FilePath { text = path, path = path, line = Nothing }, after )


trimDots : List Char -> List Char
trimDots token =
    token |> List.reverse |> dropWhile ((==) '.') |> List.reverse


dropWhile : (Char -> Bool) -> List Char -> List Char
dropWhile drop chars =
    case chars of
        c :: more ->
            if drop c then
                dropWhile drop more

            else
                chars

        [] ->
            []


{-| A path has a "/" and no empty segment, and ends in a name with an extension.
An absolute path must be under the project.
-}
isFilePath : String -> String -> Bool
isFilePath project path =
    let
        absolute : Bool
        absolute =
            String.startsWith "/" path

        parts : List String
        parts =
            String.split "/"
                (String.dropLeft
                    (if absolute then
                        1

                     else
                        0
                    )
                    path
                )
    in
    (not absolute || (project /= "" && String.startsWith (project ++ "/") path))
        && List.length parts
        >= 2
        && not (List.any String.isEmpty parts)
        && hasExtension (List.reverse parts |> List.head |> Maybe.withDefault "")


hasExtension : String -> Bool
hasExtension name =
    case List.reverse (String.split "." name) of
        extension :: _ :: _ ->
            String.left 1 extension
                |> String.any Char.isAlphaNum

        _ ->
            False


isPathChar : Char -> Bool
isPathChar c =
    Char.isAlphaNum c || c == '-' || c == '_' || c == '.' || c == '/'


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


{-| The letters and digits after the hyphen, then the dotted digit groups.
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


{-| The longest prefix whose characters all pass `keep`, and what follows it.
-}
spanWhile : (Char -> Bool) -> List Char -> ( List Char, List Char )
spanWhile keep chars =
    spanOnto keep [] chars


{-| `spanWhile` with the characters already taken, last first.
-}
spanOnto : (Char -> Bool) -> List Char -> List Char -> ( List Char, List Char )
spanOnto keep taken chars =
    case chars of
        c :: more ->
            if keep c then
                spanOnto keep (c :: taken) more

            else
                ( List.reverse taken, chars )

        [] ->
            ( List.reverse taken, [] )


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
