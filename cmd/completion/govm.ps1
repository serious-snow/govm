Register-ArgumentCompleter -Native -CommandName govm -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)

    $request = @(
        foreach ($element in ($commandAst.CommandElements | Select-Object -Skip 1)) {
            if ($element.Extent.EndOffset -gt ($cursorPosition - $wordToComplete.Length)) {
                break
            }
            if ($element -is [System.Management.Automation.Language.StringConstantExpressionAst]) {
                $element.Value
            } else {
                $element.Extent.Text
            }
        }
    )
    if ($wordToComplete.StartsWith('-')) {
        $request += $wordToComplete
    }
    & govm @request --generate-shell-completion 2>$null | ForEach-Object {
        $parts = $_ -split ':', 2
        $candidate = $parts[0]
        if ($candidate -and $candidate.StartsWith($wordToComplete, [System.StringComparison]::OrdinalIgnoreCase)) {
            $description = if ($parts.Length -eq 2 -and $parts[1]) { $parts[1] } else { $candidate }
            [System.Management.Automation.CompletionResult]::new($candidate, $candidate, 'ParameterValue', $description)
        }
    }
}
