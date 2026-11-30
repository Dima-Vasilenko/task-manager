package auth

import "testing"

func TestCorrectGenerating(t *testing.T) {
	var manager RefreshTokenGenerator = &RefreshTokenManager{}
	res, err := manager.GenerateRefreshToken()
	if err != nil {
		t.Fatalf("error in generating: %v", err)
	}

	if res.PlainToken == "" || len(res.PlainToken) != 43 {
		t.Errorf("unexpected format of plain token")
	}

	if res.TokenHash == "" || len(res.TokenHash) != 64 {
		t.Errorf("unexpected format of token hash")
	}
}

func TestTwiceTokenGenerating(t *testing.T) {
	var manager RefreshTokenGenerator = &RefreshTokenManager{}
	res, err := manager.GenerateRefreshToken()
	if err != nil {
		t.Fatalf("error in generating: %v", err)
	}
	resTwice, errTwice := manager.GenerateRefreshToken()
	if errTwice != nil {
		t.Errorf("error in generating: %v", errTwice)
	}

	if res == resTwice {
		t.Errorf("unexpect equilence of tokens")
	}
}

func TestHashCorrespondsPlainToken(t *testing.T) {
	var manager RefreshTokenGenerator = &RefreshTokenManager{}
	res, err := manager.GenerateRefreshToken()
	if err != nil {
		t.Fatalf("error in generating: %v", err)
	}

	hashOfPlain := manager.Hash(res.PlainToken)
	if hashOfPlain != res.TokenHash {
		t.Errorf("reciece: %v, but expect: %v", hashOfPlain, res.TokenHash)
	}
}
