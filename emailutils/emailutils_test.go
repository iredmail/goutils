package emailutils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsEmail(t *testing.T) {
	// Invalid
	assert.False(t, IsEmail("abc"))
	assert.False(t, IsEmail("abc.com"))
	assert.False(t, IsEmail("user.123@abc@abc.com"))
	assert.False(t, IsEmail("user@domain"))
	assert.False(t, IsEmail("win-q1hgaa9hc1g$@b.io")) // $
	assert.False(t, IsEmail("lcastaã±eda@ruska.com.pe"))

	// Valid
	assert.True(t, IsEmail("user@abc.com"))
	assert.True(t, IsEmail("user+abc@abc.com"))
	assert.True(t, IsEmail("user.abc@abc.com"))
	assert.True(t, IsEmail("user.123@abc.com"))
	assert.True(t, IsEmail("o'hara@abc.com"))     // '
	assert.True(t, IsEmail("user~name@abc.com"))  // ~
	assert.True(t, IsEmail("user*name@abc.com"))  // *
	assert.True(t, IsEmail("user**name@abc.com")) // **
	assert.True(t, IsEmail("user*@abc.com"))
	assert.True(t, IsEmail("user*name@[192.168.1.1]"))
	assert.True(t, IsEmail("user*@[192.168.1.1]"))
	assert.False(t, IsEmail("user@*.com"))
	assert.False(t, IsEmail("user@example.*"))
	assert.True(t, IsEmail("user@sub3.sub2.sub1.com"))
	assert.True(t, IsEmail("lcastaeda@ruska.com.pe"))
	assert.True(t, IsEmail("bounces+32777391-f0d7-user=iii.com@em6987.great.com"))
	assert.True(t, IsEmail("%61brief58@source.invalid"))
	assert.True(t, IsEmail("brief58%teil@source.invalid"))
	assert.True(t, IsEmail("brief58%@source.invalid"))
	assert.True(t, IsEmail("%user@[192.168.1.1]"))
	assert.True(t, IsEmail("user%name@[192.168.1.1]"))
	assert.True(t, IsEmail("user%@[192.168.1.1]"))

	// IP address as domain part.
	assert.True(t, IsEmail("user@[192.168.1.1]"))
	assert.True(t, IsEmail("user@[2001:db8::1]"))
	assert.False(t, IsEmail("user@[999.168.1.1]"))
	assert.False(t, IsEmail("user@[]"))
}

func TestIsEmailRejectsLeadingAsterisk(t *testing.T) {
	tests := []struct {
		name  string
		email string
	}{
		{name: "传统域名", email: "*user@example.com"},
		{name: "仅星号 local-part", email: "*@example.com"},
		{name: "IP 字面量域名", email: "*user@[192.168.1.1]"},
		{name: "仅星号 local-part IP 字面量域名", email: "*@[192.168.1.1]"},
		{name: "首尾空白后的前导星号", email: "  *user@example.com  "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.False(t, IsEmail(tt.email), "email=%q", tt.email)
		})
	}
}

func TestIsEmailRejectsSlash(t *testing.T) {
	tests := []struct {
		name  string
		email string
	}{
		{name: "前导斜杠", email: "/user@example.com"},
		{name: "中间斜杠", email: "user/name@example.com"},
		{name: "末尾斜杠", email: "user/@example.com"},
		{name: "前导斜杠 IP 域名", email: "/user@[192.168.1.1]"},
		{name: "中间斜杠 IP 域名", email: "user/name@[192.168.1.1]"},
		{name: "末尾斜杠 IP 域名", email: "user/@[192.168.1.1]"},
		{name: "含扩展的中间斜杠", email: "user/name+ext@example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.False(t, IsEmail(tt.email), "email=%q", tt.email)
		})
	}
}

func TestIsEmailCurlyBraces(t *testing.T) {
	tests := []struct {
		name  string
		email string
	}{
		{
			name:  "Microsoft 365 system mailbox",
			email: "SystemMailbox{1f05a927-99e4-498a-9a95-a1eebbaef5d5}@progressiveinsurance.com.my",
		},
		{
			name:  "braces at local part boundaries",
			email: "{SystemMailbox}@example.com",
		},
		{
			name:  "IP address domain",
			email: "SystemMailbox{1f05a927-99e4-498a-9a95-a1eebbaef5d5}@[192.168.1.1]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.True(t, IsEmail(tt.email))
		})
	}
}

func TestIsDomain(t *testing.T) {
	// IsDomain
	assert.True(t, IsDomain("abc.com"))
	assert.True(t, IsDomain("0.io"))
	assert.True(t, IsDomain("x.io"))
	assert.True(t, IsDomain("0000.io"))
	assert.True(t, IsDomain("u22.x.io"))
	assert.True(t, IsDomain("_spf.gmail.com"))
	assert.False(t, IsDomain("com"))
	assert.False(t, IsDomain("abcdefg"))
	assert.False(t, IsDomain("114.114.114.114"))
	assert.False(t, IsDomain("1234"))
	assert.False(t, IsDomain(".abc.com"))
	assert.False(t, IsDomain("192.168"))
}

func TestIsFQDN(t *testing.T) {
	// IsFQDN
	assert.True(t, IsFQDN("mail.demo.io"))
	assert.False(t, IsFQDN("demo"))
}

func TestExtractDomain(t *testing.T) {
	assert.Equal(t, ExtractDomain("user@A.io"), "a.io")
	assert.Equal(t, ExtractDomain("user@[192.168.1.1]"), "192.168.1.1")
}

func TestExtractDomains(t *testing.T) {
	assert.Equal(t, 0, len(ExtractDomains([]string{})))
	assert.Equal(t, []string{"a.io"}, ExtractDomains([]string{"user@A.io"}))
	assert.Equal(t, []string{"a.io", "b.io"}, ExtractDomains([]string{"user@A.io", "user2@a.IO", "user@B.io"}))
	assert.Equal(t, []string{"a.io", "b.io", "c.io"}, ExtractDomains([]string{"1@c.io", "1@a.io", "2@b.IO", "1@b.io", "2@a.IO", "3@c.io"}))
}

func TestExtractUsername(t *testing.T) {
	assert.Equal(t, ExtractUsername("user"), "user")          // invalid email
	assert.Equal(t, ExtractUsername("user@A.io"), "user")     // valid
	assert.Equal(t, ExtractUsername("user+ext@A.io"), "user") // valid with extension
	assert.Equal(t, ExtractUsername("User*@A.io"), "user*")
	assert.Equal(t, ExtractUsername("*User@A.io"), "*User@A.io")
}

func TestStripExtension(t *testing.T) {
	// Username address extension
	assert.Equal(t, StripExtension("User@A.Io"), "user@a.io")
	assert.Equal(t, StripExtension("User+ext-123=456@a.iO"), "user@a.io")
	assert.Equal(t, StripExtension("User-123=456@A.iO"), "user-123=456@a.io")
	assert.Equal(t, StripExtension("User*+Ext@A.Io"), "user*@a.io")
	assert.Equal(t, StripExtension("*User+Ext@A.Io"), "*User+Ext@A.Io")
}

func TestParseNameAndAddress(t *testing.T) {
	name := "Name"
	email := "u@d.io"

	// 正常
	addr, err := ParseNameAndAddress(`Name <U@D.io>`)
	assert.Nil(t, err)
	assert.Equal(t, name, addr.Name)
	assert.Equal(t, email, addr.Address)

	// email 地址带单引号
	addr, err = ParseNameAndAddress(`Name <'u@d.io'>`)
	assert.Nil(t, err)
	assert.Equal(t, name, addr.Name)
	assert.Equal(t, email, addr.Address)

	// 名字和 email 都带单引号
	addr, err = ParseNameAndAddress(`'Name' <'u@d.io'>`)
	assert.Nil(t, err)
	assert.Equal(t, name, addr.Name)
	assert.Equal(t, email, addr.Address)

	// iso-8859-9
	addr, err = ParseNameAndAddress("=?iso-8859-9?Q?Javuz_Ma=FElak?= <user@domain.tr>")
	assert.Nil(t, err)
	assert.Equal(t, "Javuz Maşlak", addr.Name)
	assert.Equal(t, "user@domain.tr", addr.Address)

	// Name 和 Address 之间有换行。Microsoft 发出的邮件常有这样的格式。
	s := `Microsoft account team
	<account-security-noreply@accountprotection.microsoft.com>`
	addr, err = ParseNameAndAddress(s)
	assert.Nil(t, err)
	assert.Equal(t, "Microsoft account team", addr.Name)
	assert.Equal(t, "account-security-noreply@accountprotection.microsoft.com", addr.Address)

	s = `"=?utf-8?Q?=E5=BC=80=E6=99=AE=E7=A5=A8=E5=8A=A0=E5=BE=AE=E4=BF=A1:17376744614
 =E6=99=95=E6=9B=B4=E5=AE=B9=E7=A0=B8=E5=85=85=E7=BA=B9=E5=8D=89=E7=BB=85=E6=84=8Finfo@iredmail.orginfo@iredmail.org?=" <cwlqlwqgq@ohwtf.com>`
	addr, err = ParseNameAndAddress(s)
	assert.Nil(t, err)
	assert.Equal(t, "cwlqlwqgq@ohwtf.com", addr.Address)

	s = `GameStop & Comenity Capital Bank 
 <GameStop-apply@e.breadfinancial.com>`
	addr, err = ParseNameAndAddress(s)
	assert.Nil(t, err)
	assert.Equal(t, "GameStop & Comenity Capital Bank", addr.Name)
	assert.Equal(t, "gamestop-apply@e.breadfinancial.com", addr.Address)

	// 使用 IP 地址作为域名。
	/*
		ip := "172.16.1.1"

		addrs := []string{
			`Name <u@[172.16.1.1]>`,     // 正常
			`Name <'u@[172.16.1.1]'>`,   // email 地址带单引号
			`'Name' <'u@[172.16.1.1]'>`, // 名字和 email 都带单引号
		}

		for _, v := range addrs {
			addr, err = ParseNameAndAddress(v)
			assert.Nil(t, err)
			assert.Equal(t, ip, addr.String())
		}
	*/

	// gb2312，且 display name 里带逗号
	addr, err = ParseNameAndAddress("=?gb2312?B?1cW7zbHyIFpoYW5nLCBIdWFuZ2Jpbg==?= <user@domain.com>")
	assert.Nil(t, err)
	assert.Equal(t, "张煌彬 Zhang, Huangbin", addr.Name)
	assert.Equal(t, "user@domain.com", addr.Address)

	// Name 里有多个 `<`
	// addr, err = ParseAddress("Display < Name <user@domain.com>")
	// assert.Nil(t, err)
	// assert.Equal(t, "Display < Name", addr.Name)
	// assert.Equal(t, "user@domain.com", addr.Address)

	// Name 里有逗号
	// addr, err = ParseAddress("Display, Name <user@domain.com>")
	// assert.Nil(t, err)
	// assert.Equal(t, "Display, Name", addr.Name)
	// assert.Equal(t, "user@domain.com", addr.Address)

	addr, err = ParseNameAndAddress("Name <bounces+32777391-f0d7-user=iii.com@em6987.great.com>")
	assert.Nil(t, err)
	assert.Equal(t, "Name", addr.Name)
	assert.Equal(t, "bounces+32777391-f0d7-user=iii.com@em6987.great.com", addr.Address)

	// Address 里的地址不是规范的 email
	// mail.ParseAddress() 认为 `Name <user>` 是合法的。
	_, err = ParseNameAndAddress("Name <user>")
	assert.NotNil(t, err)
}

func TestParseAddressList(t *testing.T) {
	// 单个地址
	addrs, emails, err := ParseAddressList(`Name <U@D.io>`)
	assert.Nil(t, err)
	assert.Len(t, addrs, 1)
	assert.Equal(t, "Name", addrs[0].Name)
	assert.Equal(t, "u@d.io", addrs[0].Address)
	assert.Equal(t, []string{"u@d.io"}, emails)

	// 多个以逗号分隔的地址，用户名和域名转换为小写
	addrs, emails, err = ParseAddressList(`Alice <Alice@Example.COM>, Bob <BOB@example.com>, charlie@EXAMPLE.com`)
	assert.Nil(t, err)
	assert.Len(t, addrs, 3)
	assert.Equal(t, "Alice", addrs[0].Name)
	assert.Equal(t, "alice@example.com", addrs[0].Address)
	assert.Equal(t, "Bob", addrs[1].Name)
	assert.Equal(t, "bob@example.com", addrs[1].Address)
	assert.Equal(t, "", addrs[2].Name)
	assert.Equal(t, "charlie@example.com", addrs[2].Address)
	assert.Equal(t, []string{"alice@example.com", "bob@example.com", "charlie@example.com"}, emails)

	// 带地址扩展：addrs 里用户名和域名转换为小写，但地址扩展保留大小写；
	// emails 里不含地址扩展，且已排序。
	addrs, emails, err = ParseAddressList(`Name <UsEr+LoG@ExAmPlE.CoM>, Other <Admin+AbC-123@Domain.Org>`)
	assert.Nil(t, err)
	assert.Len(t, addrs, 2)
	assert.Equal(t, "user+LoG@example.com", addrs[0].Address)
	assert.Equal(t, "admin+AbC-123@domain.org", addrs[1].Address)
	assert.Equal(t, []string{"admin@domain.org", "user@example.com"}, emails)

	// 同一基础地址带不同扩展：emails 里保留重复项（不去重）
	addrs, emails, err = ParseAddressList(`<user+a@example.com>, <user+B@example.com>`)
	assert.Nil(t, err)
	assert.Len(t, addrs, 2)
	assert.Equal(t, "user+a@example.com", addrs[0].Address)
	assert.Equal(t, "user+B@example.com", addrs[1].Address)
	assert.Equal(t, []string{"user@example.com", "user@example.com"}, emails)

	// 名字和 email 带单引号
	addrs, emails, err = ParseAddressList(`'Name' <'u@d.io'>, 'Name2' <'u2@d.io'>`)
	assert.Nil(t, err)
	assert.Len(t, addrs, 2)
	assert.Equal(t, "Name", addrs[0].Name)
	assert.Equal(t, "u@d.io", addrs[0].Address)
	assert.Equal(t, "Name2", addrs[1].Name)
	assert.Equal(t, "u2@d.io", addrs[1].Address)
	// 已排序：'2' < '@'
	assert.Equal(t, []string{"u2@d.io", "u@d.io"}, emails)

	// Name 和 Address 之间有换行
	s := `Microsoft account team
	<account-security-noreply@accountprotection.microsoft.com>, Other
	<other@example.com>`
	addrs, emails, err = ParseAddressList(s)
	assert.Nil(t, err)
	assert.Len(t, addrs, 2)
	assert.Equal(t, "Microsoft account team", addrs[0].Name)
	assert.Equal(t, "account-security-noreply@accountprotection.microsoft.com", addrs[0].Address)
	assert.Equal(t, "Other", addrs[1].Name)
	assert.Equal(t, "other@example.com", addrs[1].Address)
	assert.Equal(t, []string{"account-security-noreply@accountprotection.microsoft.com", "other@example.com"}, emails)

	// MIME 编码的 display name
	addrs, emails, err = ParseAddressList("=?iso-8859-9?Q?Javuz_Ma=FElak?= <user@domain.tr>, =?gb2312?B?1cW7zbHyIFpoYW5nLCBIdWFuZ2Jpbg==?= <user@domain.com>")
	assert.Nil(t, err)
	assert.Len(t, addrs, 2)
	assert.Equal(t, "Javuz Maşlak", addrs[0].Name)
	assert.Equal(t, "user@domain.tr", addrs[0].Address)
	assert.Equal(t, "张煌彬 Zhang, Huangbin", addrs[1].Name)
	assert.Equal(t, "user@domain.com", addrs[1].Address)
	// 已排序，与 addrs 顺序不同
	assert.Equal(t, []string{"user@domain.com", "user@domain.tr"}, emails)

	// 空字符串
	addrs, emails, err = ParseAddressList("")
	if err == nil {
		assert.Len(t, addrs, 0)
		assert.Len(t, emails, 0)
	}

	// 无效地址
	_, _, err = ParseAddressList("Name <user>")
	assert.NotNil(t, err)
}

func TestFilterValidEmails(t *testing.T) {
	emails := []string{"a", "b.io", "user@c.io", "d@", "e@f.com", "g+ext@h.com", "User*@A.IO", "*User@A.IO"}
	valid, invalid := FilterValidEmails(emails)
	assert.Equal(t, []string{"user@c.io", "e@f.com", "g+ext@h.com", "user*@a.io"}, valid)
	assert.Equal(t, []string{"a", "b.io", "d@", "*user@a.io"}, invalid)
}

func TestFilterValidDomains(t *testing.T) {
	domains := []string{"a", "b.io", "test.com", "b"}
	valid, invalid := FilterValidDomains(domains)
	assert.Equal(t, []string{"b.io", "test.com"}, valid)
	assert.Equal(t, []string{"a", "b"}, invalid)
}

func TestNetwork(t *testing.T) {
	assert.True(t, IsWildcardAddr("172.13.1.*"))
	assert.True(t, IsWildcardAddr("172.13.*.1"))
	assert.True(t, IsWildcardAddr("172.*.1.1"))
	assert.False(t, IsWildcardAddr("172.2.*"))
	assert.False(t, IsWildcardAddr("172.256.*.1"))

	assert.True(t, IsWildcardIPv4("172.31.1.*"))
	assert.False(t, IsWildcardIPv4("172.256.1.*"))
	assert.False(t, IsWildcardIPv4("172.1.*"))
}

func TestToLower(t *testing.T) {
	// Test with a valid email address
	email := "UsEr+LoG@ExAmPlE.CoM"
	expected := "user+LoG@example.com"
	result := ToLowerWithExt(email)
	assert.Equal(t, expected, result)

	// Test with an email address with no extension
	email = "UsEr@ExAmple.CoM"
	expected = "user@example.com"
	result = ToLowerWithExt(email)
	assert.Equal(t, expected, result)

	// Test with an invalid email address
	email = "invalid email address"
	expected = "invalid email address"
	result = ToLowerWithExt(email)
	assert.Equal(t, expected, result)

	// Test with an email address with no username
	email = "example.com"
	expected = "example.com"
	result = ToLowerWithExt(email)
	assert.Equal(t, expected, result)

	// Test with an email address with no domain
	email = "user@example"
	expected = "user@example"
	result = ToLowerWithExt(email)
	assert.Equal(t, expected, result)
}

func TestToLowerWithExt_TrimsOnlySurroundingWhitespace(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "preserve whitespace within all components",
			input: " \tUsEr \t+ \tLoG \t@ \tExAmPlE.CoM \r\n",
			want:  "user \t+ \tLoG \t@ \texample.com",
		},
		{name: "without extension", input: " \tUsEr@ExAmPlE.CoM\n", want: "user@example.com"},
		{name: "without extension and internal whitespace", input: "UsEr \t@ \tExAmPlE.CoM", want: "user \t@ \texample.com"},
		{name: "whitespace only", input: " \t\r\n ", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ToLowerWithExt(tt.input), "input=%q", tt.input)
		})
	}
}

func TestIsTLDDomain(t *testing.T) {
	// Valid TLD domains
	assert.True(t, IsTLDDomain("aB"))  // Minimum length (2 characters)
	assert.True(t, IsTLDDomain("a-B")) // Hyphen with mixed case
	assert.True(t, IsTLDDomain("A-b")) // Hyphen with mixed case
	assert.True(t, IsTLDDomain("com"))
	assert.True(t, IsTLDDomain("org"))
	assert.True(t, IsTLDDomain("COM"))
	assert.True(t, IsTLDDomain("ORG"))
	assert.True(t, IsTLDDomain("Co"))
	assert.True(t, IsTLDDomain("iO"))
	assert.True(t, IsTLDDomain("APP"))
	assert.True(t, IsTLDDomain("Example"))
	assert.True(t, IsTLDDomain("a-B-c"))
	assert.True(t, IsTLDDomain("X-1-2-3"))
	assert.True(t, IsTLDDomain("abcDEFghiJKLmnoPQRstuVWXY")) // 25 characters
	assert.True(t, IsTLDDomain("ABCDEFGHIJKLMNOPQRSTUVWXY")) // 25 uppercase characters

	// Invalid TLD domains
	assert.False(t, IsTLDDomain(""))
	assert.False(t, IsTLDDomain("a"))                          // Too short
	assert.False(t, IsTLDDomain("abcdefghijklmnopqrstuvwxyz")) // Too long (26 characters)
	assert.False(t, IsTLDDomain("com."))
	assert.False(t, IsTLDDomain(".com"))
	assert.False(t, IsTLDDomain("example.com"))
	assert.False(t, IsTLDDomain("c_o_m"))       // Underscore
	assert.False(t, IsTLDDomain("домен"))       // Non-ASCII characters
	assert.False(t, IsTLDDomain("com!"))        // Special character
	assert.False(t, IsTLDDomain("-com"))        // Starts with hyphen
	assert.False(t, IsTLDDomain("com-"))        // Ends with hyphen
	assert.False(t, IsTLDDomain("192.168.1.1")) // IP address
	assert.False(t, IsTLDDomain("192"))         // Cannot be all digits
	assert.False(t, IsTLDDomain("local host"))  // Space not allowed
	assert.False(t, IsTLDDomain("A"))           // Single uppercase character (too short)
}

func TestExtractEmailsInCommaString(t *testing.T) {
	type D struct {
		input  string
		output []string
	}

	data := []D{
		// One email
		{"u1@a.io", []string{"u1@a.io"}},

		// Multiple emails
		{"u1@a.io, u2@a.io, u3@a.io", []string{"u1@a.io", "u2@a.io", "u3@a.io"}},

		// Invalid emails will be discarded
		{"u1@a.io, u2@a.io, invalid-email", []string{"u1@a.io", "u2@a.io"}},

		// Email with address extension
		{"u1@a.io, u2+Ext@a.io", []string{"u1@a.io", "u2+Ext@a.io"}},

		// Email with an asterisk in local-part
		{"U1*@A.io, U2*Ext@a.io, *U3@A.io", []string{"u1*@a.io", "u2*ext@a.io"}},

		// Email with upper cases in username and domain parts.
		{"UsEr1@A.iO, uSeR2+ExT@a.io", []string{"user1@a.io", "user2+ExT@a.io"}},
	}

	for _, d := range data {
		emails := ExtractEmailsInCommaString(d.input)
		assert.Equal(t, d.output, emails)
	}
}

func TestGenDotPrefixedAllSubDomains(t *testing.T) {
	assert.Equal(t,
		GenDotPrefixedAllSubDomains("s3.s2.s1.com"),
		[]string{".s3.s2.s1.com", ".s2.s1.com", ".s1.com", ".com"})

	assert.Equal(t,
		[]string{".s2.s1.com", ".s1.com", ".com"},
		GenDotPrefixedAllSubDomains("s2.s1.com"))

	assert.Equal(t,
		GenDotPrefixedAllSubDomains("s1.com"),
		[]string{".s1.com", ".com"})

	assert.Equal(t, []string(nil), GenDotPrefixedAllSubDomains("com"))
	assert.Equal(t, []string(nil), GenDotPrefixedAllSubDomains(""))
}

func TestExtractUsernameExtDomain(t *testing.T) {
	username, ext, domain, ok := ExtractUsernameExtDomain("not-an-email")
	assert.False(t, ok)
	assert.Equal(t, "", username)
	assert.Equal(t, "", ext)
	assert.Equal(t, "", domain)

	username, ext, domain, ok = ExtractUsernameExtDomain("UsEr+LoG@ExAmPlE.CoM")
	assert.True(t, ok)
	assert.Equal(t, "user", username)
	assert.Equal(t, "LoG", ext)
	assert.Equal(t, "example.com", domain)

	username, ext, domain, ok = ExtractUsernameExtDomain("UsEr@ExAmPlE.CoM")
	assert.True(t, ok)
	assert.Equal(t, "user", username)
	assert.Equal(t, "", ext)
	assert.Equal(t, "example.com", domain)

	username, ext, domain, ok = ExtractUsernameExtDomain("user+TAG@[192.168.1.1]")
	assert.True(t, ok)
	assert.Equal(t, "user", username)
	assert.Equal(t, "TAG", ext)
	assert.Equal(t, "[192.168.1.1]", domain)

	username, ext, domain, ok = ExtractUsernameExtDomain("UsEr*+LoG@A.IO")
	assert.True(t, ok)
	assert.Equal(t, "user*", username)
	assert.Equal(t, "LoG", ext)
	assert.Equal(t, "a.io", domain)

	username, ext, domain, ok = ExtractUsernameExtDomain("*UsEr+LoG@A.IO")
	assert.False(t, ok)
	assert.Empty(t, username)
	assert.Empty(t, ext)
	assert.Empty(t, domain)
}

func TestExtractUsernameAndDomain(t *testing.T) {
	username, domain, valid := ExtractUsernameAndDomain("User*@A.IO")
	assert.True(t, valid)
	assert.Equal(t, "user*", username)
	assert.Equal(t, "a.io", domain)

	username, domain, valid = ExtractUsernameAndDomain("*User@A.IO")
	assert.False(t, valid)
	assert.Empty(t, username)
	assert.Empty(t, domain)
}

func TestExtractExtension(t *testing.T) {
	assert.Equal(t, "ext", ExtractExtension("User*+ext@A.IO"))
	assert.Empty(t, ExtractExtension("*User+ext@A.IO"))
}

func TestToLowerWithoutExt(t *testing.T) {
	assert.Equal(t, "user*@example.com", ToLowerWithoutExt("UsEr*+LoG@ExAmPlE.CoM"))
	assert.Equal(t, "*UsEr+LoG@ExAmPlE.CoM", ToLowerWithoutExt("*UsEr+LoG@ExAmPlE.CoM"))
}

func TestObfuscateAddresses(t *testing.T) {
	assert.Equal(t, []string{"us*@*.io"}, ObfuscateAddresses("User*@A.IO"))
	assert.Empty(t, ObfuscateAddresses("*User@A.IO"))
}
